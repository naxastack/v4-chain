package bitcoin_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"
)

// The full D15 recovery/reorg fixture remains unchanged. T01's shared-process
// contract reuses its real P2P, K-depth, crash/replay and bank-credit assertions.
func TestLiveD19TSSObserverDeposit(t *testing.T) {
	if os.Getenv("NAXA_D19_SHARED") != "1" {
		t.Skip("explicit D19 shared-process admission required")
	}
	t.Setenv("NAXA_D15_LIVE", "1")
	t.Setenv("NAXA_D19_EMBED_TSS", "1")
	runD15DepositWorkflow(t, nil, true)
}

func assertD19SharedProcesses(t *testing.T, n *validatorNetwork) {
	t.Helper()
	for _, node := range n.nodes {
		pid := node.process.Process.Pid
		deadline := time.Now().Add(10 * time.Second)
		for {
			raw, e := os.ReadFile(node.logPath)
			if e != nil {
				t.Fatal(e)
			}
			scanner := bufio.NewScanner(bytes.NewReader(raw))
			scanner.Buffer(make([]byte, 4096), 1<<20)
			healthy := 0
			for scanner.Scan() {
				var state struct {
					Message, Phase string
					PID            int
					Failed         bool
				}
				if json.Unmarshal(scanner.Bytes(), &state) == nil && state.Message == "TSS_STATE" && state.PID == pid {
					// Require two consecutive actual reports from this PID. RPC can be
					// replay-ready before the local API, and old successes cannot mask a
					// subsequent failed or closed report.
					if state.Phase == "observing" && !state.Failed {
						healthy++
					} else {
						healthy = 0
					}
				}
			}
			if e = scanner.Err(); e != nil {
				t.Fatal(e)
			}
			if healthy >= 2 {
				break
			}
			if !time.Now().Before(deadline) {
				t.Fatal("embedded TSS did not become stably healthy in current observer process", pid)
			}
			time.Sleep(200 * time.Millisecond)
		}
		children, e := os.ReadFile(fmt.Sprintf("/proc/%d/task/%d/children", pid, pid))
		if e != nil || len(bytes.TrimSpace(children)) != 0 {
			t.Fatal("node exited or spawned a resident child", e)
		}
		t.Logf("D19_SHARED_PID_PASS pid=%d observer=credited tss=observing stable_reports=2 resident_children=0", pid)
	}
}
