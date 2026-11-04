package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"naxa.local/tssnetworkvalidation/internal/runner"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestDKGIndependentWorkers(t *testing.T) {
	b := binary(t)
	for _, tc := range []struct{ n, threshold int }{{3, 2}, {3, 3}, {4, 2}, {4, 3}} {
		t.Run(fmt.Sprintf("n%d-t%d", tc.n, tc.threshold), func(t *testing.T) {
			for round := 0; round < 2; round++ {
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
				report, e := runner.RunDKG(ctx, b, stateParent(t), tc.n, tc.threshold)
				cancel()
				if e != nil {
					t.Fatal(e)
				}
				pids := map[int]bool{}
				var root [32]byte
				for i, s := range report.Workers {
					r := s.Resources
					if r.PID == os.Getpid() || pids[r.PID] || r.Status != "completed" {
						t.Fatal("not independent completed worker")
					}
					pids[r.PID] = true
					if i > 0 && root != s.Root.RootID {
						t.Fatal("root disagreement")
					}
					root = s.Root.RootID
					// Local reload does not invoke Keygen. Check persisted state and share
					// after all process-owned databases have been closed.
					home := fmt.Sprintf("%s/node-%c", report.StateRoot, 'A'+i)
					queryCtx, stopQuery := context.WithTimeout(context.Background(), 5*time.Second)
					raw, e := exec.CommandContext(queryCtx, b, "root-status", "--home", home, "--root-id", fmt.Sprintf("%x", root)).Output()
					stopQuery()
					if e != nil {
						t.Fatal(e)
					}
					var status keystore.RootStatus
					if e = json.Unmarshal(raw, &status); e != nil {
						t.Fatal(e)
					}
					if status.State != keystore.Active || status.KeygenCount != 0 || status.Root.RootID != root || status.Root.ChainCode != s.Root.ChainCode {
						t.Fatal("restart changed root or reran keygen")
					}
				}
				raw, e := json.Marshal(report)
				if e != nil {
					t.Fatal(e)
				}
				t.Log(string(raw))
			}
		})
	}
}
