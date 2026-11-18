package bitcoin_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dydxprotocol/v4-chain/protocol/indexer/recovery"
)

type d8IndexerFixture struct {
	command                        *exec.Cmd
	done                           chan error
	ready, finish, result, logPath string
	records, baseline              string
	log                            *os.File
	api, token                     string
	stopped                        bool
}

func TestLiveD8T02ProjectionPipeline(t *testing.T) {
	if os.Getenv("NAXA_D8_INDEXER_LIVE") != "1" {
		t.Skip("explicit isolated Indexer admission required")
	}
	t.Setenv(t06Live, "1")
	t.Setenv("NAXA_D19_EMBED_TSS", "1")
	t.Setenv("NAXA_D19_WITHDRAWAL_SETTLEMENT_LIVE", "1")
	TestLiveD19TradeAndAutoBroadcast(t)
}

func d8Command(t *testing.T, mode, config string) *exec.Cmd {
	t.Helper()
	node, script := os.Getenv("NAXA_D8_NODE"), os.Getenv("NAXA_D8_INDEXER_SCRIPT")
	if !filepath.IsAbs(node) || !filepath.IsAbs(script) {
		t.Fatal("explicit absolute validation runtime and script required")
	}
	return exec.Command(node, script, mode, config)
}
func startD8Indexer(t *testing.T, n *validatorNetwork) *d8IndexerFixture {
	t.Helper()
	f := &d8IndexerFixture{ready: filepath.Join(n.work, "indexer-ready"), finish: filepath.Join(n.work, "indexer-finish.json"), result: filepath.Join(n.work, "indexer-result.json"), logPath: filepath.Join(n.work, "indexer.log")}
	for _, arg := range n.nodes[0].args {
		if strings.HasPrefix(arg, "--api.address=") {
			f.api = strings.Replace(strings.TrimPrefix(arg, "--api.address="), "tcp://", "http://", 1)
		}
	}
	if f.api == "" {
		t.Fatal("fixture has no API")
	}
	f.records = filepath.Join(n.work, "indexer-source-records.jsonl")
	f.baseline = filepath.Join(n.work, "indexer-baseline.json")
	f.token = filepath.Join(n.nodes[0].home, "config", "indexer-recovery.token")
	// Wait for actual broker acknowledgments before removing only public replay data.
	eventually(t, 90*time.Second, func() bool {
		for _, v := range n.nodes {
			var m struct {
				LastSent int64 `json:"lastSent"`
			}
			raw, e := os.ReadFile(filepath.Join(v.home, "data", "indexer-outbox", "manifest.json"))
			if e != nil || json.Unmarshal(raw, &m) != nil || m.LastSent < 4 {
				return false
			}
		}
		return true
	})
	var expected recovery.Record
	for i, v := range n.nodes {
		path := filepath.Join(v.home, "data", "indexer-outbox", "0000000002.block")
		var record recovery.Record
		readFixtureJSON(t, path, &record)
		if e := record.Validate(); e != nil {
			t.Fatal(e)
		}
		if i == 0 {
			expected = record
		} else if record.Digest != expected.Digest {
			t.Fatal("validator replay bytes diverged")
		}
		if e := os.Remove(path); e != nil {
			t.Fatal(e)
		}
	}
	raw, e := d8Command(t, "purge", "").CombinedOutput()
	n.retain("indexer-purge.json.txt", raw)
	if e != nil {
		t.Fatal(e, string(raw))
	}
	token, e := os.ReadFile(f.token)
	if e != nil {
		t.Fatal(e)
	}
	request, e := http.NewRequest("GET", f.api+"/naxa/indexer/block?height=2", nil)
	if e != nil {
		t.Fatal(e)
	}
	request.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(token)))
	response, e := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if e != nil {
		t.Fatal(e)
	}
	body, e := io.ReadAll(io.LimitReader(response.Body, 6<<20))
	response.Body.Close()
	if e != nil || response.StatusCode != 200 {
		t.Fatalf("retained Comet history fallback: status=%d error=%v body=%s", response.StatusCode, e, body)
	}
	var restored recovery.Record
	if e = json.Unmarshal(body, &restored); e != nil || restored.Digest != expected.Digest {
		t.Fatal("canonical fallback differs", e)
	}
	n.retain("indexer-history-fallback.json.txt", body)
	config := filepath.Join(n.work, "indexer-driver.json")
	fixtureJSON(t, config, map[string]string{"chain": n.chain, "api": f.api, "tokenFile": f.token, "ready": f.ready, "finish": f.finish, "result": f.result, "records": f.records, "baseline": f.baseline})
	f.log, e = os.OpenFile(f.logPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	f.command = d8Command(t, "consume", config)
	f.command.Stdout = f.log
	f.command.Stderr = f.log
	if e = f.command.Start(); e != nil {
		t.Fatal(e)
	}
	f.done = make(chan error, 1)
	go func() { f.done <- f.command.Wait() }()
	t.Cleanup(func() {
		if !f.stopped {
			_ = f.command.Process.Signal(os.Interrupt)
			select {
			case <-f.done:
			case <-time.After(10 * time.Second):
				_ = f.command.Process.Kill()
				<-f.done
			}
			f.stopped = true
		}
		_ = f.log.Close()
		n.retain("indexer-consumer.log.txt", mustRead(t, f.logPath))
		for _, artifact := range []struct{ path, name string }{{f.records, "indexer-source-records.jsonl.txt"}, {f.baseline, "indexer-baseline.json.txt"}} {
			if info, e := os.Stat(artifact.path); e == nil {
				if info.Size() > 64<<20 {
					t.Error("public artifact capture exceeded budget")
					continue
				}
				n.retain(artifact.name, mustRead(t, artifact.path))
			}
		}
	})
	eventually(t, 90*time.Second, func() bool {
		select {
		case e := <-f.done:
			f.stopped = true
			t.Fatal("Indexer exited", e, string(mustRead(t, f.logPath)))
		default:
		}
		_, e := os.Stat(f.ready)
		return e == nil
	})
	return f
}
func finishD8Indexer(t *testing.T, n *validatorNetwork) {
	t.Helper()
	f := n.d8Indexer
	fixtureJSON(t, f.finish, map[string]int64{"height": n.height(n.nodes[0])})
	n.retain("indexer-final-checkpoint.json.txt", mustRead(t, f.finish))
	select {
	case e := <-f.done:
		f.stopped = true
		if e != nil {
			t.Fatal("Indexer integration", e, string(mustRead(t, f.logPath)))
		}
	case <-time.After(25 * time.Minute):
		t.Fatal("Indexer replay timed out")
	}
	n.retain("indexer-result.json.txt", mustRead(t, f.result))
	t.Log(fmt.Sprintf("D8_T02_PIPELINE_PASS canonical_history=true empty_db_replay=true result=%s", string(mustRead(t, f.result))))
}
