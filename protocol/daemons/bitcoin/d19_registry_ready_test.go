package bitcoin_test

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// TSS and Bitcoin deliberately share a PID and log stream. Only Bitcoin's
// indexed_next records can establish observer readiness; stale PIDs cannot.
func latestD19Observer(raw []byte, pid int) (liveProgress, bool) {
	var last liveProgress
	found := false
	for _, line := range bytes.Split(raw, []byte{'\n'}) {
		var fields map[string]json.RawMessage
		if json.Unmarshal(line, &fields) != nil || fields["indexed_next"] == nil {
			continue
		}
		var p liveProgress
		if json.Unmarshal(line, &p) == nil && p.PID == pid {
			last = p
			found = true
		}
	}
	return last, found
}
func TestD19ObserverReadinessUsesCurrentBitcoinRecord(t *testing.T) {
	raw := []byte("{\"pid\":7,\"phase\":\"waiting_transport\",\"indexed_next\":5}\n{\"pid\":7,\"phase\":\"observing\"}\n{\"pid\":6,\"phase\":\"failed\",\"indexed_next\":0}\n")
	got, ok := latestD19Observer(raw, 7)
	if !ok || got.Phase != "waiting_transport" || got.Next != 5 {
		t.Fatal(got, ok)
	}
	raw = append(raw, []byte("{\"pid\":7,\"phase\":\"failed\",\"indexed_next\":0,\"error\":\"context deadline exceeded\"}\n")...)
	got, ok = latestD19Observer(raw, 7)
	if !ok || got.Phase != "failed" {
		t.Fatal("old success masked current failure", got, ok)
	}
	if _, ok = latestD19Observer(raw, 8); ok {
		t.Fatal("old process admitted as new process")
	}
}

// Do not hide a production admission failure behind a fixture restart.
func waitD19RegistryReady(t *testing.T, n *validatorNetwork, node *voteNode) {
	t.Helper()
	deadline := time.Now().Add(135 * time.Second)
	for time.Now().Before(deadline) {
		raw, e := os.ReadFile(node.logPath)
		if e != nil {
			t.Fatal(e)
		}
		p, ok := latestD19Observer(raw, node.process.Process.Pid)
		if ok && p.Phase == "failed" {
			t.Fatal("terminal observer admission failure", p)
		}
		if ok && p.Phase == "waiting_transport" && p.Next >= 5 {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("observer registry readiness did not converge")
}

// Deliberately exceed the former global 120-second registry admission budget.
// Only the policy is delayed: no process restart or local state reset is allowed.
func waitD19DelayedPolicy(t *testing.T, n *validatorNetwork) {
	t.Helper()
	deadline := time.Now().Add(130 * time.Second)
	for time.Now().Before(deadline) {
		for _, node := range n.nodes {
			raw, err := os.ReadFile(node.logPath)
			if err != nil {
				t.Fatal(err)
			}
			p, ok := latestD19Observer(raw, node.process.Process.Pid)
			if !ok || p.Phase != "waiting_registry" || p.Next != 0 {
				t.Fatal("observer left registry wait before policy activation", p, ok)
			}
		}
		time.Sleep(time.Second)
	}
	t.Log("D19_DELAYED_POLICY_WAIT_PASS")
}

func TestD15SigningAccountRequiresCompleteMetadata(t *testing.T) {
	number, sequence, err := d15SigningAccount([]byte(`{"account":{"address":"alice","account_number":"2","sequence":"7"}}`), "alice")
	if err != nil || number != "2" || sequence != "7" {
		t.Fatal(number, sequence, err)
	}
	// Amino omits zero-valued account numbers and sequences.
	for _, raw := range []string{
		`{"account":{"type":"cosmos-sdk/BaseAccount","value":{"address":"alice","sequence":"1"}}}`,
		`{"account":{"type":"cosmos-sdk/BaseAccount","value":{"address":"alice"}}}`,
	} {
		n, _, e := d15SigningAccount([]byte(raw), "alice")
		if e != nil || n != "0" {
			t.Fatal(n, e)
		}
	}
	for _, raw := range []string{`{}`, `{"account":{"address":"alice","sequence":"0"}}`, `{"account":{"address":"bob","account_number":"0","sequence":"0"}}`} {
		if _, _, err := d15SigningAccount([]byte(raw), "alice"); err == nil {
			t.Fatal("incomplete metadata accepted", raw)
		}
	}
}
