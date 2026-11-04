package tssvalidation

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/taurusgroup/multi-party-sig/pkg/party"
)

func TestCoreRegtestSuite(t *testing.T) {
	if os.Getenv("NAXA_TSS_REGTEST") != "1" {
		t.Skip("explicit isolated Core opt-in required")
	}
	base := os.Getenv("NAXA_TSS_STATE_PARENT")
	if base == "" {
		t.Fatal("explicit state parent required")
	}
	dir, e := os.MkdirTemp(base, "naxa-tss-regtest-integration.")
	if e != nil {
		t.Fatal(e)
	}
	port, e := strconv.Atoi(os.Getenv("NAXA_TSS_RPC_PORT"))
	if e != nil {
		t.Fatal("explicit port required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	r, e := RunRegtest(ctx, RegtestOptions{StateDir: dir, CoreBin: os.Getenv("NAXA_TSS_CORE_BIN"), RPCPort: port})
	if e != nil {
		t.Fatal(e)
	}
	if !r.CoreStopped || r.Network != "regtest" || len(r.Cases) != 5 {
		t.Fatal("incomplete suite")
	}
	for _, c := range r.Cases {
		if len(c.Addresses) != 10 || len(c.Paths) != 10 || len(c.Payments) != 20 {
			t.Fatal("missing old/new payment")
		}
		seen := map[string]map[string]bool{}
		for _, address := range c.Addresses {
			if seen[address] != nil {
				t.Fatal("duplicate address")
			}
			seen[address] = map[string]bool{}
		}
		for _, p := range c.Payments {
			if !p.InputSpent || !p.BadWitnessRejected || !p.DuplicateSafe || p.Confirmations < 1 || p.InputSat != p.RecipientSat+p.ChangeSat+p.FeeSat {
				t.Fatal("receipt invariant")
			}
			if seen[p.Address] == nil || seen[p.Address][p.Kind] {
				t.Fatal("duplicate or unknown address payment")
			}
			seen[p.Address][p.Kind] = true
			for i, address := range c.Addresses {
				if address == p.Address && !reflect.DeepEqual(c.Paths[i], p.Path) {
					t.Fatal("receipt path mismatch")
				}
			}
		}
		for _, kinds := range seen {
			if len(kinds) != 2 || !kinds["old-utxo"] || !kinds["new-utxo"] {
				t.Fatal("address not fully spent")
			}
		}
	}
	grow, shrink := r.Cases[3], r.Cases[4]
	if grow.Case != "add-member" || shrink.Case != "remove-member" || !reflect.DeepEqual(grow.PreviousMembers, []party.ID{"A", "B", "C"}) || !reflect.DeepEqual(grow.Members, []party.ID{"A", "B", "C", "D"}) || !reflect.DeepEqual(shrink.PreviousMembers, grow.Members) || !reflect.DeepEqual(shrink.Members, grow.PreviousMembers) || shrink.PreviousEpoch != grow.Epoch || shrink.Epoch != grow.Epoch+1 || grow.Root != shrink.Root || grow.ChainCode != shrink.ChainCode || !reflect.DeepEqual(grow.Addresses, shrink.Addresses) {
		t.Fatal("growth/shrink continuity")
	}
	b, e := json.Marshal(r)
	if e != nil {
		t.Fatal(e)
	}
	t.Log(string(b))
}

func TestCoreRegtestCancellation(t *testing.T) {
	if os.Getenv("NAXA_TSS_REGTEST") != "1" {
		t.Skip("explicit isolated Core opt-in required")
	}
	base := os.Getenv("NAXA_TSS_STATE_PARENT")
	if base == "" {
		t.Fatal("explicit state parent required")
	}
	dir, e := os.MkdirTemp(base, "naxa-tss-regtest-cancel.")
	if e != nil {
		t.Fatal(e)
	}
	port, e := strconv.Atoi(os.Getenv("NAXA_TSS_RPC_PORT"))
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, e := RunRegtest(ctx, RegtestOptions{StateDir: dir, CoreBin: os.Getenv("NAXA_TSS_CORE_BIN"), RPCPort: port})
		done <- e
	}()
	var pid int
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for pid == 0 {
		select {
		case <-deadline.C:
			t.Fatal("owned Core PID did not appear")
		case e := <-done:
			t.Fatal("suite ended before cancellation", e)
		case <-tick.C:
			b, e := os.ReadFile(filepath.Join(dir, "regtest", "bitcoind.pid"))
			if e == nil {
				pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
			}
		}
	}
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal("cancellation class", e)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("cancelled suite did not return")
	}
	if e := syscall.Kill(pid, 0); e != syscall.ESRCH {
		t.Fatal("owned Core remained alive", pid, e)
	}
	t.Logf("cancelled owned Core pid=%d, reaped; state=%s", pid, dir)
}
