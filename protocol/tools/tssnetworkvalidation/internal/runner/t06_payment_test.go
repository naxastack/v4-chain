package runner

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	reg "naxa.local/tssnetworkvalidation/internal/bitcoinregtest"
)

func TestT06FaultRecoveredRegtestPayment(t *testing.T) {
	if os.Getenv("NAXA_TSS_T06_INTEGRATION") != "1" || os.Getenv("NAXA_TSS_REGTEST") != "1" {
		t.Skip("explicit isolated fault/Core test required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	parent := t.TempDir()
	if e := os.Chmod(parent, 0700); e != nil {
		t.Fatal(e)
	}
	state := t.TempDir()
	if e := os.Chmod(state, 0700); e != nil {
		t.Fatal(e)
	}
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	core, e := reg.StartOwnedCore(ctx, reg.Options{StateDir: state, CoreBin: os.Getenv("NAXA_TSS_CORE_BIN"), RPCPort: port})
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if e := core.Close(); e != nil {
			t.Error(e)
		}
	}()
	c := core.Client()
	var raw json.RawMessage
	if e = c.Call(ctx, "createwallet", []string{"funding"}, &raw); e != nil {
		t.Fatal(e)
	}
	c.Wallet = "funding"
	var miner string
	if e = c.Call(ctx, "getnewaddress", []string{"", "bech32m"}, &miner); e != nil {
		t.Fatal(e)
	}
	if e = reg.Mine(ctx, c, miner, 101); e != nil {
		t.Fatal(e)
	}
	module, e := filepath.Abs("../..")
	if e != nil {
		t.Fatal(e)
	}
	binary := filepath.Join(t.TempDir(), "tss-network-validation")
	goexe := os.Getenv("NAXA_TSS_TEST_GO")
	if goexe == "" {
		goexe = "/usr/local/go/bin/go"
	}
	if e = BuildValidationBinary(ctx, goexe, module, binary); e != nil {
		t.Fatal(e)
	}
	build, e := source(binary)
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("public worker build: %+v", build)
	var funding reg.Funding
	var receipt reg.Receipt
	hooks := &maintenanceHooks{}
	hooks.Before = func(ctx context.Context, p *Plan, h maintenance.History, stage int) error {
		current, e := h.Current()
		if e != nil {
			return e
		}
		derived, e := bitcoin.DerivePath(bitcoin.PublicRoot{Point: current.RootPoint, ChainCode: current.ChainCode}, []uint32{0, 0})
		if e != nil {
			return e
		}
		out, e := bitcoin.BuildOutput(derived)
		if e != nil {
			return e
		}
		funding, e = reg.FundAddress(ctx, c, miner, out.Address)
		return e
	}
	hooks.After = func(ctx context.Context, p *Plan, h maintenance.History, stage int, _ *MaintenanceSessionReport) error {
		recipient, e := reg.Script(miner)
		if e != nil {
			return e
		}
		payment, e := bitcoin.BuildPayment(funding.UTXO, recipient, funding.UTXO.Script, 50000, 2000)
		if e != nil {
			return e
		}
		// A completed preflight is not broadcast. Build a fresh crash session from
		// its public manifest; never load or combine participant Configs.
		preflight, e := SignPaymentWithWorkers(ctx, binary, p, h, []uint32{0, 0}, payment, 0)
		if e != nil {
			return e
		}
		next := *p
		next.Manifest = preflight.Manifest
		if _, e = rand.Read(next.Manifest.SessionID[:]); e != nil {
			return e
		}
		raw, e := json.Marshal(next.Manifest)
		if e != nil {
			return e
		}
		next.ManifestFile = filepath.Join(p.Root, "t06-crash-manifest.json")
		if e = store.WritePublicExclusive(next.ManifestFile, raw); e != nil {
			return e
		}
		var children []*Process
		for _, role := range next.Manifest.Participants {
			child, e := StartSigningWorker(ctx, binary, &next, role.NodeID, h.Initial.Root.RootID)
			if e != nil {
				StopAll(children)
				return e
			}
			children = append(children, child)
		}
		defer func() {
			if e := StopAll(children); e != nil {
				t.Error(e)
			}
		}()
		for _, child := range children {
			for {
				if _, e = store.ReadPublic(child.readyFile, 65536); e == nil {
					break
				}
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-child.Done():
					return fmt.Errorf("worker exited before ready")
				case <-time.After(10 * time.Millisecond):
				}
			}
		}
		if e = children[0].Kill(); e != nil {
			return e
		}
		killed, e := children[0].Wait(ctx)
		if e != nil || killed.ExitCode != -1 {
			return fmt.Errorf("unexpected killed result %v %v", killed.ExitCode, e)
		}
		if e = StopAll(children[1:]); e != nil {
			return e
		}
		role := next.Manifest.Participants[0]
		replay, e := StartSigningWorker(ctx, binary, &next, role.NodeID, h.Initial.Root.RootID)
		if e != nil {
			return e
		}
		defer StopAll([]*Process{replay})
		refused, e := replay.Wait(ctx)
		if e != nil || refused.ExitCode != 3 {
			return fmt.Errorf("reused crash session accepted: %d %v", refused.ExitCode, e)
		}
		fresh, e := SignPaymentWithWorkers(ctx, binary, p, h, []uint32{0, 0}, payment, 0)
		if e != nil {
			return e
		}
		// Only the fresh session's transaction is broadcast; unknown response must
		// recover by the original txid instead of spending the input twice.
		rpc := &lostBroadcast{RPC: c}
		receipt, e = reg.PayAndVerify(ctx, rpc, miner, funding, payment, fresh.Workers[0].Signature)
		if e != nil {
			return e
		}
		if !receipt.BroadcastRecovered || fresh.Manifest.OldEpoch != 2 {
			return fmt.Errorf("missing current-epoch recovery")
		}
		return nil
	}
	report, e := runMaintenanceValidation(ctx, binary, parent, "replace", hooks)
	if e != nil {
		t.Fatal(e)
	}
	if report.Status != "completed" || !receipt.InputSpent || receipt.Confirmations < 1 {
		t.Fatal("incomplete recovered payment")
	}
	t.Logf("public receipt txid=%s epoch=2 confirmations=%d recovered=%v", receipt.TxID, receipt.Confirmations, receipt.BroadcastRecovered)
}
