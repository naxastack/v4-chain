package integration_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"naxa.local/tssnetworkvalidation/internal/runner"
)

func binary(t *testing.T) string {
	t.Helper()
	if os.Getenv("NAXA_TSS_P2P_INTEGRATION") != "1" {
		t.Skip("explicit multi-process loopback integration required")
	}
	out := filepath.Join(t.TempDir(), "tss-network-validation")
	root, e := filepath.Abs("..")
	if e != nil {
		t.Fatal(e)
	}
	g := os.Getenv("NAXA_TSS_TEST_GO")
	if g == "" {
		g = filepath.Join(runtime.GOROOT(), "bin", "go")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if e := runner.BuildValidationBinary(ctx, g, root, out); e != nil {
		t.Fatal(e)
	}
	return out
}
func stateParent(t *testing.T) string {
	t.Helper()
	if base := os.Getenv("NAXA_TSS_DEBUG_PARENT"); base != "" {
		p, e := os.MkdirTemp(base, "test-")
		if e != nil {
			t.Fatal(e)
		}
		t.Logf("retained private test state outside Git: %s", p)
		return p
	}
	p := filepath.Join(t.TempDir(), "owned")
	if e := os.Mkdir(p, 0700); e != nil {
		t.Fatal(e)
	}
	return p
}
func logReport(t *testing.T, r runner.Report) {
	t.Helper()
	raw, e := json.Marshal(r)
	if e != nil {
		t.Fatal(e)
	}
	t.Log(string(raw))
}
func probe(t *testing.T, b string, n, rounds int) {
	t.Helper()
	for i := 0; i < rounds; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		r, e := runner.RunProbe(ctx, b, stateParent(t), n)
		cancel()
		if e != nil {
			t.Fatalf("round %d: %v", i, e)
		}
		if len(r.Workers) != n {
			t.Fatal("wrong worker count")
		}
		pids := map[int]bool{}
		for _, s := range r.Workers {
			if s.PID <= 0 || s.PID == os.Getpid() || pids[s.PID] || s.Status != "completed" || s.Broadcasts != 1 || s.AfterFD > s.BeforeFD {
				t.Fatalf("bad independent worker: %+v", s)
			}
			pids[s.PID] = true
		}
		logReport(t, r)
	}
}
func TestThreeWorkerProbe(t *testing.T)     { probe(t, binary(t), 3, 2) }
func TestFourWorkerProbe(t *testing.T)      { probe(t, binary(t), 4, 2) }
func TestTenWorkerProbeBudget(t *testing.T) { probe(t, binary(t), 10, 1) }
func TestKilledWorkerRestart(t *testing.T) {
	b := binary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	r, e := recoveryProbe(ctx, b, stateParent(t))
	if e != nil {
		t.Fatal(e)
	}
	if r.KilledExit == 0 || r.ReplayExit != 3 || len(r.NewSession.Workers) != 3 {
		t.Fatalf("recovery: %+v", r)
	}
	raw, _ := json.Marshal(r)
	t.Log(string(raw))
}
func TestCanceledWorkerStops(t *testing.T) {
	b := binary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r, e := cancellationProbe(ctx, b, stateParent(t))
	if e != nil {
		t.Fatal(e)
	}
	if r.ExitCode != 5 {
		t.Fatalf("cancelled worker: %+v", r)
	}
	t.Logf("pid=%d exit=%d owned process stopped", r.PID, r.ExitCode)
}
func TestWrongIdentityWorkerRefused(t *testing.T) {
	b := binary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r, e := wrongIdentityProbe(ctx, b, stateParent(t))
	if e != nil {
		t.Fatal(e)
	}
	if r.ExitCode != 3 {
		t.Fatalf("wrong identity: %+v", r)
	}
	t.Logf("pid=%d exit=%d wrong network identity refused", r.PID, r.ExitCode)
}
