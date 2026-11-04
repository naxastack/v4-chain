package bitcoin_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

// This oracle intentionally does not import production classification/issuance.
// It audits the bounded, bank-only, no-redemption regtest workload, not global BTC.
type D15JournalPage struct {
	Height int64
	After  uint64
	Page   btc.QueryJournalResponse
}
type D15Owner struct {
	Address string
	Amount  int64
}
type D15OwnerPage struct {
	Height        int64
	Request, Next []byte
	Owners        []D15Owner
}
type D15AuditSource struct {
	TxID   string
	Vout   uint32
	Source btc.QuerySourceResponse
}
type D15UTXO struct {
	TxID      string
	Vout      uint32
	Found     bool
	Amount    int64
	Script    []byte
	BestBlock string
}
type D15Counter struct {
	Height, WindowID    uint64
	BlockSat, WindowSat int64
}
type D15AuditInput struct {
	Phase, Chain, AppHash, CoreStart, CoreEnd string
	SDKHeight, QueriedHeight                  int64
	CoreHeight                                uint32
	Blocks, HistoricalBlocks                  [][]byte
	Bindings                                  []btc.DepositAddressView
	JournalPages                              []D15JournalPage
	OwnerPages                                []D15OwnerPage
	Credits                                   []btc.CreditView
	Sources                                   []D15AuditSource
	UTXOs                                     []D15UTXO
	Summary                                   btc.QueryReserveSummaryResponse
	BankSupply                                int64
	Counter                                   D15Counter
	Limits                                    btc.IssuanceParams
}
type D15Audit struct {
	Reserve, Supply, Unissued, Restricted, Deficit, Observed int64
	Credits                                                  int
	Balances                                                 map[string]int64
	Counter                                                  D15Counter
}
type d15Output struct {
	Owner  string
	Amount int64
	Height uint32
	Tx     *wire.MsgTx
	Spent  bool
}
type d15BookState struct {
	Active, Credited, Restricted bool
	Reason                       string
	CreditHeight, JournalID      uint64
}

func d15Outpoint(id string, vout uint32) string {
	return id + ":" + strconv.FormatUint(uint64(vout), 10)
}
func d15Add(a, b int64) (int64, error) {
	const maxMoney int64 = 21000000 * 100000000
	if a < 0 || b < 0 || a > maxMoney-b {
		return 0, fmt.Errorf("amount overflow/range")
	}
	return a + b, nil
}
func d15Merkle(txs []*wire.MsgTx) chainhash.Hash {
	var level []chainhash.Hash
	for _, tx := range txs {
		level = append(level, tx.TxHash())
	}
	for len(level) > 1 {
		var next []chainhash.Hash
		for i := 0; i < len(level); i += 2 {
			j := i + 1
			if j == len(level) {
				j = i
			}
			raw := append(bytes.Clone(level[i][:]), level[j][:]...)
			next = append(next, chainhash.DoubleHashH(raw))
		}
		level = next
	}
	if len(level) == 0 {
		return chainhash.Hash{}
	}
	return level[0]
}
func d15DecodeBlock(raw []byte) (*wire.MsgBlock, error) {
	var b wire.MsgBlock
	r := bytes.NewReader(raw)
	if len(raw) > 4<<20 || b.Deserialize(r) != nil || r.Len() != 0 || len(b.Transactions) == 0 || d15Merkle(b.Transactions) != b.Header.MerkleRoot {
		return nil, fmt.Errorf("raw block/merkle mismatch")
	}
	return &b, nil
}
func d15CanonicalOutputs(in D15AuditInput) (map[string]d15Output, map[chainhash.Hash]*wire.MsgBlock, error) {
	if len(in.Blocks) == 0 || len(in.Blocks) > 256 || len(in.Blocks) != int(in.CoreHeight)+1 || len(in.HistoricalBlocks) > 32 {
		return nil, nil, fmt.Errorf("incomplete bounded BTC history")
	}
	owners := map[string]string{}
	for _, b := range in.Bindings {
		if b.Status != "Registered" || b.Recipient == "" || len(b.Script) == 0 || b.NaxaChainId != in.Chain || b.ActivationDisputed || !b.HeadReady || !bytes.Equal(b.BitcoinGenesis, chaincfg.RegressionNetParams.GenesisHash[:]) {
			return nil, nil, fmt.Errorf("invalid permanent binding")
		}
		if _, ok := owners[string(b.Script)]; ok {
			return nil, nil, fmt.Errorf("duplicate control script")
		}
		owners[string(b.Script)] = b.Recipient
	}
	outputs := map[string]d15Output{}
	all := map[chainhash.Hash]*wire.MsgBlock{}
	everyOutput := map[string]*wire.TxOut{}
	seenTx := map[chainhash.Hash]bool{}
	var previous chainhash.Hash
	for i, raw := range in.Blocks {
		b, err := d15DecodeBlock(raw)
		if err != nil {
			return nil, nil, err
		}
		hash := b.BlockHash()
		if (i == 0 && hash != *chaincfg.RegressionNetParams.GenesisHash) || (i > 0 && b.Header.PrevBlock != previous) {
			return nil, nil, fmt.Errorf("genesis/parent mismatch")
		}
		previous = hash
		all[hash] = b
		for _, tx := range b.Transactions {
			if seenTx[tx.TxHash()] {
				return nil, nil, fmt.Errorf("duplicate canonical transaction")
			}
			seenTx[tx.TxHash()] = true
			for _, input := range tx.TxIn {
				k := d15Outpoint(input.PreviousOutPoint.Hash.String(), input.PreviousOutPoint.Index)
				if o, ok := outputs[k]; ok {
					o.Spent = true
					outputs[k] = o
				}
			}
			for v, out := range tx.TxOut {
				if out.Value < 0 || out.Value > 21000000*100000000 {
					return nil, nil, fmt.Errorf("invalid BTC amount")
				}
				k := d15Outpoint(tx.TxHash().String(), uint32(v))
				everyOutput[k] = out
				if owner := owners[string(out.PkScript)]; owner != "" && out.Value > 0 {
					if _, ok := outputs[k]; ok {
						return nil, nil, fmt.Errorf("duplicate BTC outpoint")
					}
					outputs[k] = d15Output{Owner: owner, Amount: out.Value, Height: uint32(i), Tx: tx}
				}
			}
		}
	}
	if previous.String() != in.CoreStart {
		return nil, nil, fmt.Errorf("Core tip/hash does not match raw history")
	}
	for _, binding := range in.Bindings {
		p := binding.ActivationCheckpoint
		if int(p.Height) >= len(in.Blocks) || len(p.Hash) != 32 {
			return nil, nil, fmt.Errorf("checkpoint missing")
		}
		b, _ := d15DecodeBlock(in.Blocks[p.Height])
		h := b.BlockHash()
		if !bytes.Equal(h[:], p.Hash) {
			return nil, nil, fmt.Errorf("checkpoint not canonical")
		}
	}
	// For this workload every credited payment must have entirely external,
	// materialized direct inputs. Unknown/mixed/coinbase is not silently eligible.
	for _, o := range outputs {
		for _, input := range o.Tx.TxIn {
			p, ok := everyOutput[d15Outpoint(input.PreviousOutPoint.Hash.String(), input.PreviousOutPoint.Index)]
			if !ok || owners[string(p.PkScript)] != "" {
				return nil, nil, fmt.Errorf("unsupported unknown/controlled input in audit workload")
			}
		}
	}
	for _, raw := range in.HistoricalBlocks {
		b, e := d15DecodeBlock(raw)
		if e != nil {
			return nil, nil, e
		}
		all[b.BlockHash()] = b
	}
	return outputs, all, nil
}
func rebuildD15Accounting(in D15AuditInput) (D15Audit, error) {
	out := D15Audit{Balances: map[string]int64{}}
	fail := func(s string) (D15Audit, error) { return out, fmt.Errorf("audit: %s", s) }
	app, err := hex.DecodeString(in.AppHash)
	if in.Chain == "" || in.SDKHeight <= 0 || in.SDKHeight != in.QueriedHeight || len(app) != 32 || err != nil || in.CoreStart == "" || in.CoreStart != in.CoreEnd {
		return fail("SDK/Core anchors")
	}
	if !in.Limits.Enabled || in.Limits.AssetId != 2 || in.Limits.Denom != "naxabtc" || in.Limits.WindowBlocks == 0 || in.Limits.PerOutputSat <= 0 || in.Limits.PerBlockSat <= 0 || in.Limits.WindowSat <= 0 {
		return fail("limits/asset binding missing")
	}
	outputs, blocks, err := d15CanonicalOutputs(in)
	if err != nil {
		return out, err
	}
	if in.Summary.Tip == nil || int(in.Summary.Tip.Height) != len(in.Blocks)-1 || len(in.Summary.Tip.Hash) != 32 {
		return fail("accepted tip missing")
	}
	tip, _ := chainhash.NewHash(in.Summary.Tip.Hash)
	if tip.String() != in.CoreStart {
		return fail("accepted tip differs from frozen Core")
	}
	states := map[string]d15BookState{}
	var journal []btc.JournalEntry
	var cursor uint64
	ended := false
	for pi, page := range in.JournalPages {
		if ended || page.Height != in.SDKHeight || page.After != cursor || len(journal)+len(page.Page.Entries) > 65536 {
			return fail("journal page gap/height/budget")
		}
		if len(page.Page.Entries) == 0 {
			if page.Page.NextId != 0 && page.Page.NextId != cursor {
				return fail("empty journal cursor")
			}
			ended = true
			if pi != len(in.JournalPages)-1 {
				return fail("data after terminal page")
			}
			continue
		}
		for _, j := range page.Page.Entries {
			if j.Id != cursor+1 || j.Height > uint64(in.SDKHeight) {
				return fail("journal ID/height gap")
			}
			cursor = j.Id
			journal = append(journal, j)
		}
		if page.Page.NextId != cursor {
			return fail("stalled journal cursor")
		}
	}
	if !ended {
		return fail("missing terminal journal page")
	}
	for _, j := range journal {
		id, e := chainhash.NewHash(j.Txid)
		if e != nil {
			return fail("journal txid")
		}
		key := d15Outpoint(id.String(), j.Vout)
		o, ok := outputs[key]
		if !ok || uint64(o.Amount) != j.AmountSat {
			return fail("journal output/amount mismatch")
		}
		s, exists := states[key]
		switch j.Operation {
		case "source_observed":
			if exists {
				return fail("source observed twice")
			}
			s = d15BookState{Active: true, Restricted: true}
		case "credit":
			if !exists || !s.Active || s.Credited || j.Height == 0 || o.Amount > in.Limits.PerOutputSat {
				return fail("duplicate/invalid credit event")
			}
			s.Credited = true
			s.Restricted = false
			s.CreditHeight = j.Height
			s.JournalID = j.Id
			c := out.Counter
			window := (j.Height - 1) / in.Limits.WindowBlocks
			if j.Height < c.Height || window < c.WindowID {
				return fail("credit chronology")
			}
			if c.Height != j.Height {
				c.Height = j.Height
				c.BlockSat = 0
			}
			if c.WindowID != window {
				c.WindowID = window
				c.WindowSat = 0
			}
			c.BlockSat, e = d15Add(c.BlockSat, o.Amount)
			if e != nil {
				return out, e
			}
			c.WindowSat, e = d15Add(c.WindowSat, o.Amount)
			if e != nil {
				return out, e
			}
			if c.BlockSat > in.Limits.PerBlockSat || c.WindowSat > in.Limits.WindowSat {
				return fail("credit quota exceeded")
			}
			out.Counter = c
		case "orphaned", "known_spent":
			if !exists || !s.Active {
				return fail("invalid loss transition")
			}
			s.Active = false
			s.Reason = j.Operation
		case "source_restored":
			if !exists || s.Active {
				return fail("invalid restore transition")
			}
			s.Active = true
			s.Reason = ""
		default:
			return fail("unsupported journal operation " + j.Operation)
		}
		states[key] = s
	}
	if len(states) != len(outputs) || len(in.Sources) != len(outputs) {
		return fail("source coverage")
	}
	actualSources := map[string]btc.QuerySourceResponse{}
	for _, s := range in.Sources {
		key := d15Outpoint(s.TxID, s.Vout)
		if _, ok := actualSources[key]; ok {
			return fail("duplicate source")
		}
		actualSources[key] = s.Source
	}
	actualCredits := map[string]btc.CreditView{}
	for _, c := range in.Credits {
		id, e := chainhash.NewHash(c.Txid)
		if e != nil {
			return fail("credit txid")
		}
		key := d15Outpoint(id.String(), c.Vout)
		if _, ok := actualCredits[key]; ok {
			return fail("duplicate permanent credit")
		}
		actualCredits[key] = c
	}
	var addErr error
	add := func(dst *int64, v int64) {
		if addErr == nil {
			*dst, addErr = d15Add(*dst, v)
		}
	}
	for key, o := range outputs {
		s := states[key]
		a, ok := actualSources[key]
		if !ok || a.AmountSat != uint64(o.Amount) || a.Active != s.Active || a.Credited != s.Credited || a.Restricted != s.Restricted || a.Reason != s.Reason {
			return fail("source flags/amount disagree")
		}
		c, hasCredit := actualCredits[key]
		if hasCredit != s.Credited {
			return fail("credit coverage")
		}
		if s.Credited {
			if c.AmountSat != uint64(o.Amount) || c.Recipient != o.Owner || c.Height != s.CreditHeight || c.JournalId != s.JournalID || !bytes.Equal(c.BitcoinGenesis, chaincfg.RegressionNetParams.GenesisHash[:]) || c.FirstEvidence == nil {
				return fail("permanent credit provenance")
			}
			ref := c.FirstEvidence
			h, e := chainhash.NewHash(ref.BlockHash)
			if e != nil {
				return fail("credit block hash")
			}
			b := blocks[*h]
			if b == nil || int(ref.TxIndex) >= len(b.Transactions) || !bytes.Equal(ref.Txid, c.Txid) || !bytes.Equal(ref.BitcoinGenesis, c.BitcoinGenesis) {
				return fail("credit historical position missing")
			}
			tx := b.Transactions[ref.TxIndex]
			txid := tx.TxHash()
			if !bytes.Equal(txid[:], c.Txid) || uint64(c.Vout) >= uint64(len(tx.TxOut)) || tx.TxOut[c.Vout].Value != o.Amount {
				return fail("credit transaction position/value")
			}
			add(&out.Supply, o.Amount)
			v := out.Balances[o.Owner]
			add(&v, o.Amount)
			out.Balances[o.Owner] = v
			out.Credits++
		}
		if s.Active {
			if in.CoreHeight-o.Height+1 < 2 {
				return fail("active source below frozen regtest K=2")
			}
			add(&out.Reserve, o.Amount)
			if !s.Credited {
				add(&out.Unissued, o.Amount)
				if s.Restricted {
					add(&out.Restricted, o.Amount)
				}
			}
		}
	}
	if len(actualCredits) != out.Credits || (in.Limits.MaxCredits > 0 && uint64(out.Credits) > in.Limits.MaxCredits) {
		return fail("extra credit/count budget")
	}
	if addErr != nil {
		return out, addErr
	}
	target, e := d15Add(out.Supply, out.Unissued)
	if e != nil {
		return out, e
	}
	if target > out.Reserve {
		out.Deficit = target - out.Reserve
	}
	observed := map[string]D15UTXO{}
	for _, u := range in.UTXOs {
		k := d15Outpoint(u.TxID, u.Vout)
		o, ok := outputs[k]
		if _, dupe := observed[k]; dupe || !ok {
			return fail("UTXO coverage/duplicate")
		}
		observed[k] = u
		if u.Found == o.Spent {
			return fail("UTXO spentness mismatch")
		}
		if u.Found {
			if u.BestBlock != in.CoreStart || u.Amount != o.Amount || !bytes.Equal(u.Script, o.Tx.TxOut[u.Vout].PkScript) {
				return fail("UTXO tip/value/script")
			}
			add(&out.Observed, u.Amount)
		}
	}
	if len(observed) != len(outputs) {
		return fail("incomplete Core UTXO observation")
	}
	if addErr != nil {
		return out, addErr
	}
	if err := compareD15Accounting(in, out); err != nil {
		return out, err
	}
	return out, nil
}
func compareD15Accounting(in D15AuditInput, out D15Audit) error {
	s := in.Summary
	if s.ReserveSat != uint64(out.Reserve) || s.SupplySat != uint64(out.Supply) || s.UnissuedSat != uint64(out.Unissued) || s.UnissuedRestrictedSat != uint64(out.Restricted) || s.UnissuedAvailableSat != uint64(out.Unissued-out.Restricted) || s.DeficitSat != uint64(out.Deficit) || s.ObservedReserveStatus != "NOT_INDEPENDENTLY_OBSERVED" {
		return fmt.Errorf("summary differs from independent ledger")
	}
	if s.Reconciling || (out.Deficit == 0 && (s.Paused || s.Reason != "")) {
		return fmt.Errorf("not a completed steady audit point")
	}
	if out.Deficit > 0 && (!s.Paused || s.Reason == "") {
		return fmt.Errorf("loss did not retain safety pause")
	}
	if in.Counter != out.Counter {
		return fmt.Errorf("actual quota counter differs")
	}
	var key []byte
	ended := false
	balances := map[string]int64{}
	var total int64
	for i, p := range in.OwnerPages {
		if ended || p.Height != in.SDKHeight || !bytes.Equal(key, p.Request) || len(balances) > 4096 {
			return fmt.Errorf("bank owner pagination/height")
		}
		for _, o := range p.Owners {
			if _, ok := balances[o.Address]; ok || o.Address == "" || o.Amount <= 0 {
				return fmt.Errorf("duplicate/invalid bank owner")
			}
			balances[o.Address] = o.Amount
			var err error
			total, err = d15Add(total, o.Amount)
			if err != nil {
				return err
			}
		}
		if len(p.Next) == 0 {
			ended = true
			if i != len(in.OwnerPages)-1 {
				return fmt.Errorf("owners after terminal page")
			}
		} else if bytes.Equal(p.Next, key) || len(p.Owners) == 0 {
			return fmt.Errorf("stalled bank owner page")
		}
		key = p.Next
	}
	if !ended || total != in.BankSupply || total != out.Supply || len(balances) != len(out.Balances) {
		return fmt.Errorf("bank supply/complete owner totals")
	}
	for owner, want := range out.Balances {
		if balances[owner] != want {
			return fmt.Errorf("bank recipient balance %s", owner)
		}
	}
	return nil
}

// Decimal JSON numbers are converted exactly; no float64 enters the oracle.
func d15BTCToSat(s string) (int64, error) {
	r, ok := new(big.Rat).SetString(s)
	if !ok || r.Sign() < 0 {
		return 0, fmt.Errorf("invalid BTC amount")
	}
	r.Mul(r, big.NewRat(100000000, 1))
	if !r.IsInt() || !r.Num().IsInt64() {
		return 0, fmt.Errorf("fractional/overflow sat")
	}
	v := r.Num().Int64()
	if _, e := d15Add(0, v); e != nil {
		return 0, e
	}
	return v, nil
}

func d15PureAuditInput(t *testing.T) D15AuditInput {
	t.Helper()
	gen := chaincfg.RegressionNetParams.GenesisBlock
	gh := gen.BlockHash()
	binding := func(owner string, script byte) btc.DepositAddressView {
		return btc.DepositAddressView{Status: "Registered", Recipient: owner, Script: []byte{script}, NaxaChainId: "pure-regtest", BitcoinGenesis: gh[:], HeadReady: true, ActivationCheckpoint: btc.HeaderTip{Hash: gh[:]}}
	}
	in := D15AuditInput{Phase: "pure", Chain: "pure-regtest", SDKHeight: 10, QueriedHeight: 10, AppHash: strings.Repeat("ab", 32), Bindings: []btc.DepositAddressView{binding("alice", 0x51), binding("bob", 0x53)}, Limits: btc.IssuanceParams{Enabled: true, AssetId: 2, Denom: "naxabtc", WindowBlocks: 100, PerOutputSat: 100000000, PerBlockSat: 100000000, WindowSat: 1000000000, MaxCredits: 8192}, BankSupply: 15000, Counter: D15Counter{Height: 8, BlockSat: 15000, WindowSat: 15000}}
	prev := wire.NewMsgTx(2)
	prev.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: gen.Transactions[0].TxHash()}, nil, nil))
	prev.AddTxOut(wire.NewTxOut(20000, []byte{0x52}))
	dep := wire.NewMsgTx(2)
	dep.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: prev.TxHash()}, nil, nil))
	dep.AddTxOut(wire.NewTxOut(10000, []byte{0x51}))
	dep.AddTxOut(wire.NewTxOut(5000, []byte{0x53}))
	dep.AddTxOut(wire.NewTxOut(4000, []byte{0x52}))
	extra := wire.NewMsgTx(2)
	extra.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: dep.TxHash(), Index: 2}, nil, nil))
	extra.AddTxOut(wire.NewTxOut(3000, []byte{0x52}))
	blocks := []*wire.MsgBlock{gen}
	parent := gh
	for _, tx := range []*wire.MsgTx{prev, dep, extra} {
		b := wire.NewMsgBlock(&wire.BlockHeader{Version: 1, PrevBlock: parent, MerkleRoot: tx.TxHash()})
		b.AddTransaction(tx)
		blocks = append(blocks, b)
		parent = b.BlockHash()
	}
	for _, b := range blocks {
		var raw bytes.Buffer
		b.Serialize(&raw)
		in.Blocks = append(in.Blocks, raw.Bytes())
	}
	in.CoreHeight = 3
	in.CoreStart = parent.String()
	in.CoreEnd = in.CoreStart
	in.Summary = btc.QueryReserveSummaryResponse{ReserveSat: 15000, SupplySat: 15000, ObservedReserveStatus: "NOT_INDEPENDENTLY_OBSERVED", Tip: &btc.HeaderTip{Height: 3, Hash: parent[:]}}
	id := dep.TxHash()
	bh := blocks[2].BlockHash()
	var js []btc.JournalEntry
	for i, amount := range []uint64{10000, 5000} {
		owner := []string{"alice", "bob"}[i]
		v := uint32(i)
		in.Credits = append(in.Credits, btc.CreditView{BitcoinGenesis: gh[:], Txid: id[:], Vout: v, AmountSat: amount, Recipient: owner, Height: 8, JournalId: uint64(i + 3), FirstEvidence: &btc.TxEvidenceRef{BitcoinGenesis: gh[:], BlockHash: bh[:], Txid: id[:]}})
		in.Sources = append(in.Sources, D15AuditSource{TxID: id.String(), Vout: v, Source: btc.QuerySourceResponse{AmountSat: amount, Active: true, Credited: true}})
		in.UTXOs = append(in.UTXOs, D15UTXO{TxID: id.String(), Vout: v, Found: true, Amount: int64(amount), Script: in.Bindings[i].Script, BestBlock: in.CoreStart})
		js = append(js, btc.JournalEntry{Id: uint64(i + 1), Operation: "source_observed", Txid: id[:], Vout: v, AmountSat: amount, Height: 7})
	}
	for i, amount := range []uint64{10000, 5000} {
		js = append(js, btc.JournalEntry{Id: uint64(i + 3), Operation: "credit", Txid: id[:], Vout: uint32(i), AmountSat: amount, Height: 8})
	}
	in.JournalPages = []D15JournalPage{{Height: 10, Page: btc.QueryJournalResponse{Entries: js[:2], NextId: 2}}, {Height: 10, After: 2, Page: btc.QueryJournalResponse{Entries: js[2:], NextId: 4}}, {Height: 10, After: 4}}
	in.OwnerPages = []D15OwnerPage{{Height: 10, Next: []byte{1}, Owners: []D15Owner{{"alice", 10000}}}, {Height: 10, Request: []byte{1}, Owners: []D15Owner{{"bob", 5000}}}}
	return in
}
func TestD15AccountingRejectsCorruptEvidence(t *testing.T) {
	base := d15PureAuditInput(t)
	if _, e := rebuildD15Accounting(base); e != nil {
		t.Fatal("valid oracle fixture", e)
	}
	cases := map[string]func(*D15AuditInput){
		"amount": func(i *D15AuditInput) { i.Credits[0].AmountSat++ }, "recipient": func(i *D15AuditInput) { i.Credits[0].Recipient = "mallory" }, "duplicate-credit": func(i *D15AuditInput) { i.Credits = append(i.Credits, i.Credits[0]) },
		"missing-journal": func(i *D15AuditInput) { i.JournalPages[0].Page.Entries = i.JournalPages[0].Page.Entries[1:] }, "stalled-page": func(i *D15AuditInput) { i.JournalPages[0].Page.NextId = 0 }, "missing-terminal": func(i *D15AuditInput) { i.JournalPages = i.JournalPages[:2] },
		"source": func(i *D15AuditInput) { i.Sources[0].Source.Active = false }, "sdk-height": func(i *D15AuditInput) { i.SDKHeight++ }, "core-anchor": func(i *D15AuditInput) { i.CoreEnd = "changed" }, "raw-block": func(i *D15AuditInput) { i.Blocks[2][40] ^= 1 },
		"extra-owner": func(i *D15AuditInput) { i.OwnerPages[1].Owners = append(i.OwnerPages[1].Owners, D15Owner{"module", 1}) }, "owner-page": func(i *D15AuditInput) { i.OwnerPages[1].Request = nil }, "quota": func(i *D15AuditInput) { i.Counter.BlockSat++ }, "utxo": func(i *D15AuditInput) { i.UTXOs[0].Amount++ }, "credit-position": func(i *D15AuditInput) { i.Credits[0].FirstEvidence.TxIndex = 5 },
		"summary": func(i *D15AuditInput) { i.Summary.ReserveSat++ }, "asset-binding": func(i *D15AuditInput) { i.Limits.Denom = "usdc" }, "duplicate-owner-page": func(i *D15AuditInput) { i.OwnerPages = append(i.OwnerPages, i.OwnerPages[1]) },
		"underconfirmed-active": func(i *D15AuditInput) {
			i.Blocks = i.Blocks[:3]
			b, _ := d15DecodeBlock(i.Blocks[2])
			h := b.BlockHash()
			i.CoreHeight = 2
			i.CoreStart = h.String()
			i.CoreEnd = h.String()
			i.Summary.Tip.Height = 2
			i.Summary.Tip.Hash = h[:]
			for n := range i.UTXOs {
				i.UTXOs[n].BestBlock = h.String()
			}
		},
	}
	var names []string
	for n := range cases {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			raw, _ := json.Marshal(base)
			var in D15AuditInput
			if e := json.Unmarshal(raw, &in); e != nil {
				t.Fatal(e)
			}
			cases[name](&in)
			if _, e := rebuildD15Accounting(in); e == nil {
				t.Fatal("corrupt audit accepted")
			} else {
				t.Log(e)
			}
		})
	}
	for _, s := range []string{"0.000000001", "-1", "99999999999999999999"} {
		if _, e := d15BTCToSat(s); e == nil {
			t.Fatal("invalid exact amount accepted", s)
		}
	}
}

func TestD15AccountingReplayCapturedInput(t *testing.T) {
	dir := os.Getenv("NAXA_D15_AUDIT_INPUT_DIR")
	if dir == "" {
		t.Skip("requires explicit retained audit input directory")
	}
	if !filepath.IsAbs(dir) {
		t.Fatal("absolute retained input directory required")
	}
	for _, phase := range []string{"initial", "baseline", "loss", "restored"} {
		t.Run(phase, func(t *testing.T) {
			p := filepath.Join(dir, "audit-"+phase+"-input.json.txt")
			st, e := os.Stat(p)
			if e != nil || st.Size() > 32<<20 {
				t.Fatal("bounded audit input", e)
			}
			raw, e := os.ReadFile(p)
			if e != nil {
				t.Fatal(e)
			}
			var in D15AuditInput
			d := json.NewDecoder(bytes.NewReader(raw))
			d.DisallowUnknownFields()
			if e = d.Decode(&in); e != nil {
				t.Fatal(e)
			}
			var trailing any
			if e = d.Decode(&trailing); e != io.EOF {
				t.Fatal("trailing audit material", e)
			}
			out, e := rebuildD15Accounting(in)
			if e != nil {
				t.Fatal(e)
			}
			t.Logf("phase=%s R=%d S=%d U=%d observed=%d deficit=%d", phase, out.Reserve, out.Supply, out.Unissued, out.Observed, out.Deficit)
		})
	}
}

func TestD15AccountingUnissuedAndLoss(t *testing.T) {
	t.Run("restricted-unissued", func(t *testing.T) {
		in := d15PureAuditInput(t)
		in.Credits = nil
		in.Counter = D15Counter{}
		in.BankSupply = 0
		in.OwnerPages = []D15OwnerPage{{Height: in.SDKHeight}}
		in.JournalPages = in.JournalPages[:2]
		in.JournalPages[1] = D15JournalPage{Height: in.SDKHeight, After: 2}
		for i := range in.Sources {
			in.Sources[i].Source.Credited = false
			in.Sources[i].Source.Restricted = true
		}
		in.Summary.SupplySat = 0
		in.Summary.UnissuedSat = 15000
		in.Summary.UnissuedRestrictedSat = 15000
		out, e := rebuildD15Accounting(in)
		if e != nil || out.Unissued != 15000 || out.Restricted != 15000 || out.Supply != 0 {
			t.Fatal(out, e)
		}
	})
	t.Run("retained-liability-loss", func(t *testing.T) {
		in := d15PureAuditInput(t)
		var rows []btc.JournalEntry
		for i := range in.Sources {
			in.Sources[i].Source.Active = false
			in.Sources[i].Source.Reason = "orphaned"
			c := in.Credits[i]
			rows = append(rows, btc.JournalEntry{Id: uint64(i + 5), Operation: "orphaned", Txid: c.Txid, Vout: c.Vout, AmountSat: c.AmountSat, Height: 9})
		}
		in.JournalPages[2].Page = btc.QueryJournalResponse{Entries: rows, NextId: 6}
		in.JournalPages = append(in.JournalPages, D15JournalPage{Height: in.SDKHeight, After: 6})
		in.Summary.ReserveSat = 0
		in.Summary.DeficitSat = 15000
		in.Summary.Paused = true
		in.Summary.Reason = "orphaned"
		out, e := rebuildD15Accounting(in)
		if e != nil || out.Supply != 15000 || out.Deficit != 15000 || out.Reserve != 0 || out.Observed != 15000 {
			t.Fatal(out, e)
		}
		in.Summary.Paused = false
		if _, e = rebuildD15Accounting(in); e == nil {
			t.Fatal("loss without pause accepted")
		}
	})
}
