package bitcoin_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

// All cases use real loopback Core, four single-process nodes, and P2P outbox
// material. Wallet keys are disposable fault-injection keys, never deployment keys.
func startD15ClosingFixture(t *testing.T, limits *btc.IssuanceParams) (*validatorNetwork, []registry.Entry) {
	t.Helper()
	var entries []registry.Entry
	n := startValidatorNetworkWithSpec(t, validatorNetworkSpec{ChainID: fmt.Sprintf("naxa-d15-close-%d", time.Now().UnixNano()), Powers: []int64{1, 1, 1, 1}, Issuance: limits, RegistryEntries: func(n *validatorNetwork) []registry.Entry {
		n.coreCall("createwallet", "d15-external")
		n.coreCall("createwallet", "d15-controlled")
		raw := n.coreCallResult
		n.coreCall = func(args ...string) []byte {
			out, err := raw(append([]string{"-rpcwallet=d15-external"}, args...)...)
			if err != nil {
				t.Fatalf("external wallet: %v %s", err, out)
			}
			return bytes.TrimSpace(out)
		}
		n.coreCall("settxfee", "0.00001000")
		for i := 0; i < 2; i++ {
			address := d15ControlledCall(t, n, "getnewaddress", "", "bech32")
			var info struct {
				Script string `json:"scriptPubKey"`
				IsMine bool   `json:"ismine"`
			}
			if err := json.Unmarshal(d15ControlledCall(t, n, "getaddressinfo", string(address)), &info); err != nil || !info.IsMine {
				t.Fatal("custody wallet ownership", err)
			}
			script, err := hex.DecodeString(info.Script)
			if err != nil || len(script) != 22 {
				t.Fatal("custody script", err)
			}
			entries = append(entries, registry.Entry{Recipient: n.nodes[i].owner, Script: script, CustodyKeyID: "test-root", DerivationReference: fmt.Sprintf("close-path-%d", i), GenerationReference: fmt.Sprintf("public-%d", i), KeyEpoch: 1, RuleVersion: 1})
		}
		return append([]registry.Entry(nil), entries...)
	}})
	n.captureVotes([]int64{1, 1, 1, 1})
	for i, e := range entries {
		registerD15Address(t, n, n.nodes[i], e)
	}
	raw, _ := json.Marshal(struct {
		Chain   string
		Entries []registry.Entry
		Limits  *btc.IssuanceParams
	}{n.chain, entries, limits})
	n.retain("closeout-manifest.json.txt", raw)
	return n, entries
}

func d15ControlledCall(t *testing.T, n *validatorNetwork, args ...string) []byte {
	t.Helper()
	raw, err := n.coreCallResult(append([]string{"-rpcwallet=d15-controlled"}, args...)...)
	if err != nil {
		t.Fatalf("controlled test wallet: %v %s", err, raw)
	}
	return bytes.TrimSpace(raw)
}

func readyD15ClosingPayment(t *testing.T, n *validatorNetwork, entries []registry.Entry, depth int) (chainhash.Hash, d15Bundle) {
	t.Helper()
	id := fundD15Transaction(t, n, entries)
	n.coreCall("generatetoaddress", strconv.Itoa(depth), string(n.coreCall("getnewaddress")))
	want := uint32(103 + depth)
	e := exportD15ScanEvidence(t, n, n.nodes[0], id, nil, want)
	submitD15Headers(t, n, e)
	e = exportD15ScanEvidence(t, n, n.nodes[0], id, []uint32{0, 1}, want)
	b, err := buildD15Bundle(e, id, []uint32{0, 1})
	if err != nil {
		t.Fatal(err)
	}
	var tx struct{ Confirmations int }
	if err = json.Unmarshal(n.coreCall("gettransaction", id.String()), &tx); err != nil || tx.Confirmations != depth {
		t.Fatal("independent Core confirmation depth", tx, err)
	}
	t.Logf("fresh P2P payment txid=%s confirmations=%d", id, tx.Confirmations)
	return id, b
}

func d15OneCredit(b d15Bundle, index int) d15Bundle {
	b.Credits = append([]btc.MsgCreditDeposit(nil), b.Credits[index])
	return b
}

func requireD15Quota(t *testing.T, r D15CommandResult) {
	t.Helper()
	if !r.Committed || r.Code != 1 || r.Codespace != "undefined" || !strings.Contains(r.Log, "BTC issuance limit exceeded") {
		t.Fatalf("not an actual committed quota rejection: %+v", r)
	}
}

func d15AuditPhase(t *testing.T, n *validatorNetwork, h int64, entries []registry.Entry, phase string) {
	t.Helper()
	collectD15BusinessBoundary(t, n, h, phase)
	in := collectD15AuditInput(t, n, h, entries, phase)
	out, err := rebuildD15Accounting(in)
	if err != nil {
		t.Fatal("independent closeout audit", phase, err)
	}
	raw, _ := json.Marshal(out)
	n.retain("audit-"+phase+"-result.json.txt", raw)
	t.Logf("independent closeout phase=%s H=%d R=%d S=%d U=%d deficit=%d", phase, h, out.Reserve, out.Supply, out.Unissued, out.Deficit)
}

func runD15InvalidMaterials(t *testing.T, n *validatorNetwork, id chainhash.Hash, b d15Bundle) {
	t.Helper()
	for _, kind := range []string{"network", "rule", "index", "raw", "sibling"} {
		bad := b
		bad.Proofs = append([]btc.MsgSubmitTxEvidence(nil), b.Proofs...)
		p := &bad.Proofs[len(bad.Proofs)-1]
		switch kind {
		case "network":
			p.Network = "mainnet"
		case "rule":
			p.RuleVersion = 2
		case "index":
			p.TxIndex = ^uint32(0)
		case "raw":
			p.RawTx = bytes.Clone(p.RawTx)
			p.RawTx[len(p.RawTx)-1] ^= 1
		case "sibling":
			p.MerkleSiblings = append([][]byte(nil), p.MerkleSiblings...)
			if len(p.MerkleSiblings) == 0 {
				t.Fatal("real payment proof has no sibling")
			}
			p.MerkleSiblings[0] = bytes.Clone(p.MerkleSiblings[0])
			p.MerkleSiblings[0][0] ^= 1
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		r, err := broadcastD15(ctx, n, n.nodes[2], "deposit-btc", d15BundleFile(t, n, bad))
		cancel()
		raw, _ := json.Marshal(r)
		n.retain("I04-"+kind+"-result.json.txt", raw)
		layer := "CheckTx"
		if kind == "network" || kind == "rule" || kind == "index" {
			layer = "CLI ValidateBasic"
			if err == nil || r.Exit == 0 || r.Hash != "" || !strings.Contains(r.Stderr, "Bitcoin") {
				t.Fatalf("wrong structural rejection %s: %+v %v", kind, r, err)
			}
		} else if err != nil || r.Code != 1 || r.Codespace != "undefined" || r.Log != "invalid transaction inclusion proof" || r.Committed {
			t.Fatalf("wrong cryptographic CheckTx rejection %s: %+v %v", kind, r, err)
		}
		t.Logf("I04 material=%s rejection=%s processExit=%d ABCI=%d", kind, layer, r.Exit, r.Code)
		assertD15ProofsAbsent(t, n, b)
		s := queryD15Snapshot(t, n, n.height(n.nodes[0])-1, id, nil)
		if s.Supply != 0 || s.Summary.ReserveSat != 0 || len(s.Journal) != 0 {
			t.Fatal("invalid material wrote business state", s)
		}
	}
}

// A second payment reuses a fresh external non-coinbase output, not the custody
// wallet and not the initial 101-block mining sequence.
func additionalD15Payment(t *testing.T, n *validatorNetwork, script []byte, amount int64) chainhash.Hash {
	t.Helper()
	address := string(n.coreCall("getnewaddress"))
	pid := string(n.coreCall("sendtoaddress", address, "0.00020000"))
	n.coreCall("generatetoaddress", "1", string(n.coreCall("getnewaddress")))
	var info struct {
		Script string `json:"scriptPubKey"`
	}
	if err := json.Unmarshal(n.coreCall("getaddressinfo", address), &info); err != nil {
		t.Fatal(err)
	}
	change, err := hex.DecodeString(info.Script)
	if err != nil {
		t.Fatal(err)
	}
	var prev struct{ Hex string }
	if err = json.Unmarshal(n.coreCall("gettransaction", pid), &prev); err != nil {
		t.Fatal(err)
	}
	raw, err := hex.DecodeString(prev.Hex)
	if err != nil {
		t.Fatal(err)
	}
	var tx wire.MsgTx
	if err = tx.Deserialize(bytes.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	var op *wire.OutPoint
	for i, out := range tx.TxOut {
		if out.Value == 20000 && bytes.Equal(out.PkScript, change) {
			p := wire.OutPoint{Hash: tx.TxHash(), Index: uint32(i)}
			op = &p
		}
	}
	if op == nil || amount <= 0 || amount >= 19000 {
		t.Fatal("invalid new funding output")
	}
	pay := wire.NewMsgTx(2)
	pay.AddTxIn(wire.NewTxIn(op, nil, nil))
	pay.AddTxOut(wire.NewTxOut(amount, script))
	pay.AddTxOut(wire.NewTxOut(19000-amount, change))
	return signD15Payment(t, n, pay, false)
}

func signD15Payment(t *testing.T, n *validatorNetwork, tx *wire.MsgTx, controlled bool) chainhash.Hash {
	t.Helper()
	var buf bytes.Buffer
	if err := tx.Serialize(&buf); err != nil {
		t.Fatal(err)
	}
	call := n.coreCall
	if controlled {
		call = func(a ...string) []byte { return d15ControlledCall(t, n, a...) }
	}
	var signed struct {
		Hex      string
		Complete bool
	}
	if err := json.Unmarshal(call("signrawtransactionwithwallet", hex.EncodeToString(buf.Bytes())), &signed); err != nil || !signed.Complete {
		t.Fatal("real wallet signature failed", err)
	}
	id, err := chainhash.NewHashFromStr(string(n.coreCall("sendrawtransaction", signed.Hex)))
	if err != nil {
		t.Fatal(err)
	}
	n.retain("payment-"+id.String()+".hex.txt", []byte(signed.Hex))
	return *id
}

func scanD15NewPayment(t *testing.T, n *validatorNetwork, id chainhash.Hash, vouts []uint32) D15ScanEvidence {
	t.Helper()
	n.coreCall("generatetoaddress", "2", string(n.coreCall("getnewaddress")))
	h, err := strconv.ParseUint(string(n.coreCall("getblockcount")), 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	e := exportD15ScanEvidence(t, n, n.nodes[0], id, nil, uint32(h+1))
	submitD15Headers(t, n, e)
	return exportD15ScanEvidence(t, n, n.nodes[0], id, vouts, uint32(h+1))
}

func runD15Quotas(t *testing.T, n *validatorNetwork, entries []registry.Entry, id chainhash.Hash, b d15Bundle) {
	t.Helper()
	r := submitD15(t, n, n.nodes[2], "deposit-btc", d15BundleFile(t, n, b))
	requireD15Quota(t, r)
	if !strings.Contains(r.Log, fmt.Sprintf("message index: %d", len(b.Proofs)+1)) {
		t.Fatal("quota was not the second output", r)
	}
	s := queryD15Snapshot(t, n, r.Height, id, nil)
	if s.Supply != 0 || s.Summary.ReserveSat != 0 || len(s.Journal) != 0 {
		t.Fatal("per-block failure leaked partial state", s)
	}
	assertD15ProofsAbsent(t, n, b)
	var proofHeight int64
	for _, p := range b.Proofs {
		r = submitD15Proof(t, n, p)
		requireD15Success(t, r)
		proofHeight = r.Height
	}
	d15AuditPhase(t, n, proofHeight, entries, "unissued")
	var receipts [2]D15CommandResult
	var errs [2]error
	paths := []string{d15BundleFile(t, n, d15OneCredit(b, 0)), d15BundleFile(t, n, d15OneCredit(b, 1))}
	barrier := make(chan struct{})
	var wg sync.WaitGroup
	for i := range receipts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-barrier
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
			defer cancel()
			receipts[i], errs[i] = broadcastD15(ctx, n, n.nodes[2+i], "deposit-btc", paths[i])
			if errs[i] == nil {
				receipts[i], errs[i] = waitD15Tx(ctx, n, receipts[i])
			}
		}(i)
	}
	close(barrier)
	wg.Wait()
	var height int64
	for i, receipt := range receipts {
		if errs[i] != nil {
			t.Fatal("concurrent credit transport", errs[i])
		}
		raw, _ := json.Marshal(receipt)
		n.retain(fmt.Sprintf("I05-concurrent-%d.json.txt", i), raw)
		if receipt.Code != 0 {
			requireD15Quota(t, receipt)
			receipt = submitD15(t, n, n.nodes[2+i], "deposit-btc", d15BundleFile(t, n, d15OneCredit(b, i)))
		}
		requireD15Success(t, receipt)
		if receipt.Height > height {
			height = receipt.Height
		}
	}
	s = queryD15Snapshot(t, n, height, id, []uint32{0, 1})
	if s.Supply != 15000 || s.Summary.UnissuedSat != 0 {
		t.Fatal("quota competition supply", s)
	}
	d15AuditPhase(t, n, height, entries, "quota-baseline")
	newID := additionalD15Payment(t, n, entries[0].Script, 10000)
	e := scanD15NewPayment(t, n, newID, []uint32{0})
	extra, err := buildD15Bundle(e, newID, []uint32{0})
	if err != nil {
		t.Fatal(err)
	}
	r = submitD15(t, n, n.nodes[3], "deposit-btc", d15BundleFile(t, n, extra))
	requireD15Quota(t, r)
	after := queryD15Snapshot(t, n, r.Height, id, []uint32{0, 1})
	if after.Supply != 15000 || after.Summary.ReserveSat != 15000 || len(after.Journal) != len(s.Journal) {
		t.Fatal("window quota leaked state", after)
	}
	assertD15ProofsAbsent(t, n, d15Bundle{Proofs: []btc.MsgSubmitTxEvidence{extra.Proofs[len(extra.Proofs)-1]}})
	t.Logf("I05 per-block 15000>10000 rollback; distinct payer credits=15000; window 25000>20000 rejected at H=%d", r.Height)
}

func runD15KnownSpend(t *testing.T, n *validatorNetwork, entries []registry.Entry, id chainhash.Hash, b d15Bundle) {
	t.Helper()
	for _, p := range b.Proofs {
		requireD15Success(t, submitD15Proof(t, n, p))
	}
	r := submitD15(t, n, n.nodes[2], "deposit-btc", d15BundleFile(t, n, d15OneCredit(b, 0)))
	requireD15Success(t, r)
	before := queryD15Snapshot(t, n, r.Height, id, []uint32{0})
	if before.Supply != 10000 || before.Summary.UnissuedSat != 5000 {
		t.Fatal("spent test precondition", before)
	}
	var info struct {
		Script string `json:"scriptPubKey"`
	}
	if err := json.Unmarshal(n.coreCall("getaddressinfo", string(n.coreCall("getnewaddress"))), &info); err != nil {
		t.Fatal(err)
	}
	script, err := hex.DecodeString(info.Script)
	if err != nil {
		t.Fatal(err)
	}
	spend := wire.NewMsgTx(2)
	for i := uint32(0); i < 2; i++ {
		spend.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: id, Index: i}, nil, nil))
	}
	spend.AddTxOut(wire.NewTxOut(14000, script))
	spendID := signD15Payment(t, n, spend, true)
	e := scanD15NewPayment(t, n, spendID, nil)
	var proof *btc.MsgSubmitTxEvidence
	for i := range e.Proofs {
		var tx wire.MsgTx
		if tx.Deserialize(bytes.NewReader(e.Proofs[i].RawTx)) == nil && tx.TxHash() == spendID {
			p := e.Proofs[i]
			proof = &p
		}
	}
	if proof == nil {
		t.Fatal("P2P scanner omitted real controlled-input spend evidence", spendID)
	}
	bad := d15OneCredit(b, 1)
	bad.Proofs = []btc.MsgSubmitTxEvidence{*proof}
	bad.Credits[0].Vout = 2
	r = submitD15(t, n, n.nodes[2], "deposit-btc", d15BundleFile(t, n, bad))
	if !r.Committed || r.Code != btc.ErrCreditUnavailable.ABCICode() {
		t.Fatal("spend rollback did not reach expected execution error", r)
	}
	after := queryD15Snapshot(t, n, r.Height, id, []uint32{0})
	if after.Supply != before.Supply || after.Summary.ReserveSat != 15000 || after.Summary.Paused || len(after.Journal) != len(before.Journal) {
		t.Fatal("failed SDK leaked accepted spend", after)
	}
	assertD15ProofsAbsent(t, n, bad)
	r = submitD15Proof(t, n, *proof)
	requireD15Success(t, r)
	after = queryD15Snapshot(t, n, r.Height, id, []uint32{0})
	if after.Supply != 10000 || after.Summary.ReserveSat != 0 || after.Summary.UnissuedSat != 0 || after.Summary.DeficitSat != 10000 || !after.Summary.Paused || after.Sources[0].Active || after.Credits[0].Credit.JournalId != before.Credits[0].Credit.JournalId {
		t.Fatal("known spend did not isolate or preserve liability", after)
	}
	d15AuditPhase(t, n, r.Height, entries, "known-spent")
	r = submitD15(t, n, n.nodes[3], "deposit-btc", d15BundleFile(t, n, d15OneCredit(b, 1)))
	if !r.Committed || r.Code == 0 || r.Codespace != btc.ModuleName || (r.Code != btc.ErrCreditUnavailable.ABCICode() && r.Code != btc.ErrIssuanceDisabled.ABCICode()) {
		t.Fatal("known-spent unissued credit was not rejected", r)
	}
	after = queryD15Snapshot(t, n, r.Height, id, []uint32{0})
	if after.Supply != 10000 {
		t.Fatal("known spent minted")
	}
	t.Logf("I06 real BTC spend=%s; failed SDK rolled back; known spend R=0 U=0 S=10000 deficit=10000 paused; uncredited 5000 not minted", spendID)
}

func TestLiveD15RemainingAcceptance(t *testing.T) {
	if os.Getenv("NAXA_D15_LIVE") != "1" {
		t.Skip("requires explicit NAXA_D15_LIVE=1")
	}
	t.Run("I04-I05", func(t *testing.T) {
		limits := btc.DefaultIssuanceParams()
		limits.Enabled = true
		limits.PerOutputSat = 10000
		limits.PerBlockSat = 10000
		limits.WindowSat = 20000
		limits.WindowBlocks = 10000
		n, entries := startD15ClosingFixture(t, limits)
		id, b := readyD15ClosingPayment(t, n, entries, 2)
		runD15InvalidMaterials(t, n, id, b)
		runD15Quotas(t, n, entries, id, b)
	})
	if t.Failed() {
		return
	}
	t.Run("I06", func(t *testing.T) {
		n, entries := startD15ClosingFixture(t, nil)
		id, b := readyD15ClosingPayment(t, n, entries, 2)
		runD15KnownSpend(t, n, entries, id, b)
	})
	if t.Failed() {
		return
	}
	t.Run("K-plus-1", func(t *testing.T) {
		n, entries := startD15ClosingFixture(t, nil)
		id, b := readyD15ClosingPayment(t, n, entries, 3)
		r := submitD15(t, n, n.nodes[2], "deposit-btc", d15BundleFile(t, n, b))
		requireD15Success(t, r)
		s := queryD15Snapshot(t, n, r.Height, id, []uint32{0, 1})
		if s.Supply != 15000 || s.Summary.ReserveSat != 15000 || s.Summary.UnissuedSat != 0 || s.Summary.Paused {
			t.Fatal("K+1 credit", s)
		}
		d15AuditPhase(t, n, r.Height, entries, "K-plus-1")
		r = submitD15(t, n, n.nodes[3], "deposit-btc", d15BundleFile(t, n, b))
		requireD15Success(t, r)
		after := queryD15Snapshot(t, n, r.Height, id, []uint32{0, 1})
		if after.Supply != s.Supply || len(after.Journal) != len(s.Journal) {
			t.Fatal("K+1 retry duplicated credit")
		}
		n.verifyCommittedVotes(r.Height, []int64{1, 1, 1, 1}, 0)
		t.Log("K+1 fresh independent payment and permanent retry passed")
	})
}

func TestD15CloseoutReplayCapturedInput(t *testing.T) {
	dir := os.Getenv("NAXA_D15_CLOSEOUT_INPUT_DIR")
	if dir == "" {
		t.Skip("requires captured closeout input directory")
	}
	for _, phase := range []string{"unissued", "quota-baseline", "known-spent", "K-plus-1"} {
		subdir := "I04-I05"
		if phase == "known-spent" {
			subdir = "I06"
		}
		if phase == "K-plus-1" {
			subdir = "K-plus-1"
		}
		raw, err := os.ReadFile(filepath.Join(dir, subdir, "audit-"+phase+"-input.json.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if len(raw) > 32<<20 {
			t.Fatal("bounded captured input")
		}
		var in D15AuditInput
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err = dec.Decode(&in); err != nil {
			t.Fatal(err)
		}
		if dec.Decode(new(any)) != io.EOF {
			t.Fatal("trailing captured audit input")
		}
		out, err := rebuildD15Accounting(in)
		if err != nil {
			t.Fatal(phase, err)
		}
		if phase == "unissued" && (out.Unissued != 15000 || out.Supply != 0 || out.Reserve != 15000) {
			t.Fatal("missing positive real U", out)
		}
		t.Logf("captured replay phase=%s H=%d R=%d S=%d U=%d", phase, in.SDKHeight, out.Reserve, out.Supply, out.Unissued)
		raw, err = os.ReadFile(filepath.Join(dir, subdir, "audit-"+phase+"-business-boundary.json.txt"))
		if err != nil {
			t.Fatal(err)
		}
		var boundary D15BusinessBoundary
		if err = json.Unmarshal(raw, &boundary); err != nil {
			t.Fatal(err)
		}
		if boundary.Height != in.SDKHeight {
			t.Fatal("business boundary not at audit height")
		}
		if err = validateD15BusinessBoundary(boundary); err != nil {
			t.Fatal(err)
		}
	}
}
