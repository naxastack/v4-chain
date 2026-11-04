package runner

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	worker "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
	reg "naxa.local/tssnetworkvalidation/internal/bitcoinregtest"
)

type lostBroadcast struct {
	reg.RPC
	lost       bool
	broadcasts int
}

func (c *lostBroadcast) Call(ctx context.Context, m string, a []string, out any) error {
	e := c.RPC.Call(ctx, m, a, out)
	if m == "sendrawtransaction" {
		c.broadcasts++
		if e == nil && !c.lost {
			c.lost = true
			return reg.ErrCoreRPC
		}
	}
	return e
}
func TestRealCoreWorkerPaymentAndLostBroadcast(t *testing.T) {
	if os.Getenv("NAXA_TSS_REGTEST") != "1" {
		t.Skip("explicit owned regtest admission required")
	}
	coreBin := os.Getenv("NAXA_TSS_CORE_BIN")
	if coreBin == "" {
		t.Fatal("fixed Core location required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	state := t.TempDir()
	if e := os.Chmod(state, 0700); e != nil {
		t.Fatal(e)
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	core, e := reg.StartOwnedCore(ctx, reg.Options{StateDir: state, CoreBin: coreBin, RPCPort: port})
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		if e := core.Close(); e != nil {
			t.Error(e)
		}
	}()
	c := core.Client()
	var response json.RawMessage
	if e = c.Call(ctx, "createwallet", []string{"funding"}, &response); e != nil {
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
	provenance, e := source(binary)
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("public worker build: %+v", provenance)
	parent := t.TempDir()
	if e = os.Chmod(parent, 0700); e != nil {
		t.Fatal(e)
	}
	p, e := NewDKGPlan(ctx, binary, parent, 3, 2)
	if e != nil {
		t.Fatal(e)
	}
	initial, e := RunDKGPlan(ctx, binary, p)
	if e != nil {
		t.Fatal(e)
	}
	cert, e := dkg.DecodeActivation(initial.Workers[0].ActivationCertificate)
	if e != nil {
		t.Fatal(e)
	}
	h := maintenance.History{Initial: cert}
	root := bitcoin.PublicRoot{Point: cert.Root.RootPoint, ChainCode: cert.Root.ChainCode}
	path := []uint32{0, 0}
	derived, e := bitcoin.DerivePath(root, path)
	if e != nil {
		t.Fatal(e)
	}
	out, e := bitcoin.BuildOutput(derived)
	if e != nil {
		t.Fatal(e)
	}
	funding, e := reg.FundAddress(ctx, c, miner, out.Address)
	if e != nil {
		t.Fatal(e)
	}
	recipient, e := reg.Script(miner)
	if e != nil {
		t.Fatal(e)
	}
	payment, e := bitcoin.BuildPayment(funding.UTXO, recipient, out.Script, 50000, 2000)
	if e != nil {
		t.Fatal(e)
	}
	signed, e := SignPaymentWithWorkers(ctx, binary, p.Plan, h, path, payment, 0)
	if e != nil {
		t.Fatal(e)
	}
	bad := signed.Manifest
	bad.MessageDigest = append([]byte(nil), bad.MessageDigest...)
	bad.MessageDigest[0] ^= 1
	first, _ := bad.Route(1)
	reject, e := worker.NewSigningWorker(p.Plan.Homes[first.NodeID], first.NodeID, bad, cert.Root.RootID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = reject.Run(ctx, nil); !errors.Is(e, tss.ErrConfig) {
		t.Fatal("invalid payment not rejected", e)
	}
	rpc := &lostBroadcast{RPC: c}
	receipt, e := reg.PayAndVerify(ctx, rpc, miner, funding, payment, signed.Workers[0].Signature)
	if e != nil {
		t.Fatal(e)
	}
	if !receipt.BroadcastRecovered || !receipt.BadWitnessRejected || !receipt.GoodWitnessAccepted || !receipt.InputSpent || !receipt.DuplicateSafe || receipt.Confirmations < 1 || rpc.broadcasts != 3 {
		t.Fatal("incomplete real payment recovery")
	}
	t.Logf("public receipt txid=%s confirmed=%d lost_response_recovered=%v", receipt.TxID, receipt.Confirmations, receipt.BroadcastRecovered)
	cancel()
	if e = core.Close(); e != nil || core.ExitCode() != 0 {
		t.Fatal("cancelled owner not closed", e)
	}
}

func TestRealNetworkRegtestOneScenario(t *testing.T) {
	if os.Getenv("NAXA_TSS_REGTEST") != "1" {
		t.Skip("explicit owned regtest admission required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	parent := t.TempDir()
	os.Chmod(parent, 0700)
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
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
	r, e := runNetworkRegtest(ctx, binary, NetworkRegtestOptions{StateParent: parent, CoreBin: os.Getenv("NAXA_TSS_CORE_BIN"), RPCPort: port, AllowRegtest: true}, []string{"replace"})
	if e != nil {
		t.Fatal(e)
	}
	if r.Status != "completed" || !r.CoreStopped || r.CoreExit != 0 || r.PaymentCount != 20 || len(r.PaymentFiles) != 1 || len(r.MaintenanceFiles) != 1 || len(r.TraceFiles) < 2 || len(r.Calls) != 0 {
		t.Fatal("incomplete indexed proof")
	}
	kinds := map[string]int{}
	for _, p := range r.Payments {
		kinds[p.Kind]++
		if p.Epoch != 2 || p.Required != 2 || len(p.Signers) != 2 || p.Signers[1] != 3 || !p.Receipt.InputSpent || !p.Receipt.DuplicateSafe || !p.Receipt.BadWitnessRejected || !p.Receipt.GoodWitnessAccepted {
			t.Fatal("missing new-member payment")
		}
	}
	if kinds["old-utxo"] != 10 || kinds["new-utxo"] != 10 {
		t.Fatal("old/new funding coverage")
	}
	for _, file := range append(append([]string{}, r.TraceFiles...), r.PaymentFiles...) {
		s, e := os.Stat(file)
		if e != nil || s.Size() > 1<<20 {
			t.Fatal("missing or oversized public chunk")
		}
	}
	t.Logf("public scenario completed payments=%d rpc_calls=%d core_exit=%d", r.PaymentCount, r.RPCCalls, r.CoreExit)
}
