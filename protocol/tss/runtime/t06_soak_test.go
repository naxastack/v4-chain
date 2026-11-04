package runtime

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
)

type persistentJob struct {
	Home, Node, Directory string
	Root                  [32]byte
	Manifests             []string
}
type persistentSample struct {
	Round, PID, FD, Goroutines int
	Heap, RSS                  uint64
	OwnTasks                   int32
}

func persistentWait(ctx context.Context, paths ...string) error {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for _, p := range paths {
		for {
			_, e := os.Stat(p)
			if e == nil {
				break
			}
			if !errors.Is(e, os.ErrNotExist) {
				return e
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
			}
		}
	}
	return nil
}
func currentRSS() (uint64, error) {
	raw, e := os.ReadFile("/proc/self/status")
	if e != nil {
		return 0, e
	}
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Fields(line)
		if len(f) == 3 && f[0] == "VmRSS:" {
			n, e := strconv.ParseUint(f[1], 10, 64)
			return n * 1024, e
		}
	}
	return 0, tss.ErrIO
}

// This persistent worker exists only in the test executable, not the CLI.
func TestT06PersistentWorkerChild(t *testing.T) {
	path := os.Getenv("NAXA_TSS_T06_CHILD")
	if path == "" {
		t.Skip("test subprocess only")
	}
	raw, e := store.ReadPublic(path, 65536)
	if e != nil {
		t.Fatal(e)
	}
	var job persistentJob
	if json.Unmarshal(raw, &job) != nil || len(job.Manifests) != 100 {
		t.Fatal("invalid job")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Minute)
	defer cancel()
	var samples []persistentSample
	var baseline persistentSample
	for round, path := range job.Manifests {
		raw, e := store.ReadPublic(path, manifest.MaxManifestBytes)
		if e != nil {
			t.Fatal(e)
		}
		m, e := manifest.Decode(raw)
		if e != nil {
			t.Fatal(e)
		}
		// Exercise a canceled reservation on a separate session, then a fresh success.
		if round%10 == 0 {
			bad := m
			if _, e = rand.Read(bad.SessionID[:]); e != nil {
				t.Fatal(e)
			}
			w, e := NewSigningWorker(job.Home, job.Node, bad, job.Root)
			if e != nil {
				t.Fatal(e)
			}
			w.testBoundary = func(stage string) error {
				if stage == "reserved-before-sdk" {
					return context.Canceled
				}
				return nil
			}
			if _, e = w.Run(ctx, nil); !errors.Is(e, context.Canceled) {
				t.Fatal("cancellation not observed", e)
			}
			replay, e := NewSigningWorker(job.Home, job.Node, bad, job.Root)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = replay.Run(ctx, nil); !errors.Is(e, tss.ErrReplay) {
				t.Fatal("canceled session reused", e)
			}
		}
		w, e := NewSigningWorker(job.Home, job.Node, m, job.Root)
		if e != nil {
			t.Fatal(e)
		}
		local, stop := context.WithCancel(ctx)
		result, e := w.Run(local, func(s SigningSummary) error {
			marker := filepath.Join(job.Directory, fmt.Sprintf("round-%03d-%s-ready", round, job.Node))
			if e := store.WritePublicExclusive(marker, []byte(`{"ready":true}`)); e != nil {
				return e
			}
			var paths []string
			for _, r := range m.Participants {
				paths = append(paths, filepath.Join(job.Directory, fmt.Sprintf("round-%03d-%s-ready", round, r.NodeID)))
			}
			if e := persistentWait(ctx, paths...); e != nil {
				return e
			}
			stop()
			return nil
		})
		stop()
		if e != nil || result.Resources.Status != "completed" {
			t.Fatal("persistent signing", round, e, result.Resources.Status)
		}
		if result.Resources.OwnedTasksAfter != 0 || result.Resources.AfterFD > result.Resources.BeforeFD {
			t.Fatal("session resources leaked")
		}
		marker := filepath.Join(job.Directory, fmt.Sprintf("round-%03d-%s-closed", round, job.Node))
		if e = store.WritePublicExclusive(marker, []byte(`{"closed":true}`)); e != nil {
			t.Fatal(e)
		}
		var paths []string
		for _, r := range m.Participants {
			paths = append(paths, filepath.Join(job.Directory, fmt.Sprintf("round-%03d-%s-closed", round, r.NodeID)))
		}
		if e = persistentWait(ctx, paths...); e != nil {
			t.Fatal(e)
		}
		if (round+1)%10 == 0 {
			goruntime.GC()
			var mem goruntime.MemStats
			goruntime.ReadMemStats(&mem)
			fd, e := fdCount()
			if e != nil {
				t.Fatal(e)
			}
			rss, e := currentRSS()
			if e != nil {
				t.Fatal(e)
			}
			s := persistentSample{Round: round + 1, PID: os.Getpid(), FD: fd, Goroutines: goruntime.NumGoroutine(), Heap: mem.HeapAlloc, RSS: rss, OwnTasks: result.Resources.OwnedTasksAfter}
			if round == 9 {
				baseline = s
			} else if s.FD > baseline.FD || s.Goroutines > baseline.Goroutines || s.Heap > baseline.Heap+16<<20 || s.RSS > baseline.RSS+64<<20 {
				t.Fatal("persistent resource drift", baseline, s)
			}
			if s.RSS > 256<<20 {
				t.Fatal("RSS budget")
			}
			samples = append(samples, s)
		}
	}
	raw, e = json.Marshal(samples)
	if e != nil {
		t.Fatal(e)
	}
	if e = store.WritePublicExclusive(filepath.Join(job.Directory, job.Node+"-samples.json"), raw); e != nil {
		t.Fatal(e)
	}
}

func TestT06RepeatedSessionsNoLeak(t *testing.T) {
	if os.Getenv("NAXA_TSS_T06_INTEGRATION") != "1" {
		t.Skip("explicit persistent-process test required")
	}
	m, h, jobs := epochFixture(t)
	p, e := h.Current()
	if e != nil {
		t.Fatal(e)
	}
	m.Operation = manifest.Sign
	m.Old = m.Next
	m.OldEpoch = 1
	m.NextEpoch = 1
	m.RootPoint = p.RootPoint[:]
	m.ChainCode = p.ChainCode[:]
	m.Signers = []uint16{1, 2, 3}
	m.Participants = nil
	for i, job := range jobs {
		m.Participants = append(m.Participants, manifest.RoleMember{NodeID: job.Node, RouteSlot: uint16(i + 1), OldSlot: uint16(i + 1), OldDealer: true})
	}
	dir := filepath.Dir(jobs[0].Home)
	var paths []string
	for round := 0; round < 100; round++ {
		m.Path = []uint32{0, uint32(round % 10)}
		d, e := bitcoin.DerivePath(bitcoin.PublicRoot{Point: p.RootPoint, ChainCode: p.ChainCode}, m.Path)
		if e != nil {
			t.Fatal(e)
		}
		out, e := bitcoin.BuildOutput(d)
		if e != nil {
			t.Fatal(e)
		}
		pay, e := bitcoin.BuildPayment(bitcoin.FundingUTXO{Outpoint: wire.OutPoint{Hash: chainhash.Hash{byte(round + 1)}, Index: 1}, AmountSat: 100000, Script: out.Script}, out.Script, out.Script, 50000, 2000)
		if e != nil {
			t.Fatal(e)
		}
		m.Payment, e = bitcoin.EncodePaymentRequest(pay)
		if e != nil {
			t.Fatal(e)
		}
		digest, e := bitcoin.PaymentHash(pay)
		if e != nil {
			t.Fatal(e)
		}
		m.MessageDigest = digest[:]
		if _, e = rand.Read(m.SessionID[:]); e != nil {
			t.Fatal(e)
		}
		raw, e := json.Marshal(m)
		if e != nil {
			t.Fatal(e)
		}
		path := filepath.Join(dir, fmt.Sprintf("persistent-manifest-%03d.json", round))
		if e = store.WritePublicExclusive(path, raw); e != nil {
			t.Fatal(e)
		}
		paths = append(paths, path)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 13*time.Minute)
	defer cancel()
	executable, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	var children []*exec.Cmd
	for _, job := range jobs {
		raw, e := json.Marshal(persistentJob{Home: job.Home, Node: job.Node, Directory: dir, Root: p.RootID, Manifests: paths})
		if e != nil {
			t.Fatal(e)
		}
		path := filepath.Join(dir, job.Node+"-persistent-job.json")
		if e = store.WritePublicExclusive(path, raw); e != nil {
			t.Fatal(e)
		}
		cmd := exec.CommandContext(ctx, executable, "-test.run=^TestT06PersistentWorkerChild$", "-test.v")
		cmd.Env = append(os.Environ(), "NAXA_TSS_T06_CHILD="+path)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.WaitDelay = 5 * time.Second
		if e = cmd.Start(); e != nil {
			cancel()
			for _, child := range children {
				_ = child.Wait()
			}
			t.Fatal(e)
		}
		children = append(children, cmd)
	}
	var errs []error
	finished := make(chan error, len(children))
	for _, cmd := range children {
		go func(cmd *exec.Cmd) { finished <- cmd.Wait() }(cmd)
	}
	for range children {
		if e = <-finished; e != nil {
			errs = append(errs, e)
			cancel()
		}
	}
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	for _, job := range jobs {
		raw, e := store.ReadPublic(filepath.Join(dir, job.Node+"-samples.json"), 65536)
		if e != nil {
			t.Fatal(e)
		}
		var s []persistentSample
		if json.Unmarshal(raw, &s) != nil || len(s) != 10 || s[9].Round != 100 {
			t.Fatal("missing samples")
		}
		t.Logf("public node=%s samples=%s", job.Node, raw)
	}
}
