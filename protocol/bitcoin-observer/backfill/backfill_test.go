package backfill

import (
	"bytes"
	"context"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"path/filepath"
	"testing"
)

func setup(t *testing.T, ops uint32) (*store.Store, *history.History) {
	t.Helper()
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), store.Config{Domain: [32]byte{1}, Limits: store.Limits{MaxRecords: 100, MaxBytes: 1 << 20, MaxValueBytes: 1 << 16, MaxBatchBytes: 1 << 18, MaxBatchOps: ops}})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = db.Close() })
	g := chaincfg.RegressionNetParams.GenesisHash
	s := append([]byte{0, 20}, bytes.Repeat([]byte{1}, 20)...)
	p := registry.Page{Snapshot: registry.Ref{ChainID: "naxa-test", Network: "regtest", Genesis: g[:], Height: 1, BlockID: bytes.Repeat([]byte{1}, 32), Version: 1, Digest: bytes.Repeat([]byte{2}, 32), ControlDigest: registry.Digest(g[:], [][]byte{s})}, Controls: [][]byte{s}, Addresses: []registry.Address{{ID: 1, Recipient: "alice", Script: s, Status: "Registered", ScanStartBlock: registry.Point{Hash: g[:]}}}, Anchor: registry.Point{Hash: g[:]}, Tip: registry.Point{Hash: g[:]}, Total: 1}
	if _, e = registry.InstallSnapshot(db, 0, "naxa-test", p); e != nil {
		t.Fatal(e)
	}
	h, e := history.New(db)
	if e != nil {
		t.Fatal(e)
	}
	return db, h
}

func TestSameRegistryVersionAdvancesTipWithoutRestart(t *testing.T) {
	db, h := setup(t, 100)
	var raw bytes.Buffer
	g := chaincfg.RegressionNetParams.GenesisBlock
	_ = g.Serialize(&raw)
	if _, e := h.Append(1, 0, g.BlockHash(), raw.Bytes()); e != nil {
		t.Fatal(e)
	}
	w := Worker{DB: db, History: h, Chain: "naxa-test"}
	first, e := w.Step(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	saved, e := registry.ReadSnapshot(db, "naxa-test")
	if e != nil {
		t.Fatal(e)
	}
	page := saved.Page
	page.Snapshot.Height = 2
	page.Snapshot.BlockID = bytes.Repeat([]byte{2}, 32)
	var rev uint64
	readRev := func() uint64 {
		if e := db.View(func(v store.View) error { rev = v.Revision; return nil }); e != nil {
			t.Fatal(e)
		}
		return rev
	}
	if _, e = registry.InstallSnapshot(db, readRev(), "naxa-test", page); e != nil {
		t.Fatal(e)
	}
	same, e := w.Step(context.Background())
	if e != nil || same.Snapshot != first.Snapshot || same.NextHeight != 1 {
		t.Fatal("query height restarted job", same, e)
	}
	cb := g.Transactions[0].Copy()
	cb.LockTime = 1
	b := &wire.MsgBlock{Header: g.Header, Transactions: []*wire.MsgTx{cb}}
	b.Header.PrevBlock = g.BlockHash()
	b.Header.MerkleRoot = cb.TxHash()
	b.Header.Nonce = 1
	raw.Reset()
	_ = b.Serialize(&raw)
	hash := b.BlockHash()
	if _, e = h.Append(readRev(), 1, hash, raw.Bytes()); e != nil {
		t.Fatal(e)
	}
	page.Snapshot.Height = 3
	page.Snapshot.BlockID = bytes.Repeat([]byte{3}, 32)
	page.Tip = registry.Point{Height: 1, Hash: hash[:]}
	if _, e = registry.InstallSnapshot(db, readRev(), "naxa-test", page); e != nil {
		t.Fatal(e)
	}
	next, e := w.Step(context.Background())
	if e != nil || next.Snapshot != first.Snapshot || next.NextHeight != 2 || !next.Done {
		t.Fatal("new tip restarted job", next, e)
	}
	fact, e := ReadFact(db, page, 0)
	if e != nil || fact.Registry.Height != 1 {
		t.Fatal("old provenance lost", fact, e)
	}
	fact, e = ReadFact(db, page, 1)
	if e != nil || fact.Registry.Height != 3 {
		t.Fatal(fact, e)
	}
}
func TestCompleteGenesisFactsAndProgressTogether(t *testing.T) {
	db, h := setup(t, 100)
	var b bytes.Buffer
	g := chaincfg.RegressionNetParams.GenesisBlock
	_ = g.Serialize(&b)
	if _, e := h.Append(1, 0, g.BlockHash(), b.Bytes()); e != nil {
		t.Fatal(e)
	}
	w := Worker{DB: db, History: h, Chain: "naxa-test"}
	got, e := w.Step(context.Background())
	if e != nil || !got.Done || !got.AnchorProcessed || got.NextHeight != 1 {
		t.Fatal(got, e)
	}
	again, e := w.Step(context.Background())
	if e != nil || again != got {
		t.Fatal(again, e)
	}
	if _, e := history.New(db); e != nil {
		t.Fatal(e)
	}
	// Recovery never accepts a progress marker whose pending assembly was lost.
	var revision uint64
	if e = db.View(func(v store.View) error { revision = v.Revision; return nil }); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Update(revision, func(tx *store.Tx) error { return tx.Delete(assemblyKey(got.Snapshot, 0)) }); e != nil {
		t.Fatal(e)
	}
	if _, e = w.Step(context.Background()); e == nil {
		t.Fatal("lost assembly work ignored")
	}
}
func TestMissingHistoryAndBudgetDoNotAdvance(t *testing.T) {
	db, h := setup(t, 2)
	w := Worker{DB: db, History: h, Chain: "naxa-test"}
	if _, e := w.Step(context.Background()); e == nil {
		t.Fatal("missing history skipped")
	}
	var b bytes.Buffer
	g := chaincfg.RegressionNetParams.GenesisBlock
	_ = g.Serialize(&b)
	if _, e := h.Append(1, 0, g.BlockHash(), b.Bytes()); e != nil {
		t.Fatal(e)
	}
	if _, e := w.Step(context.Background()); e == nil {
		t.Fatal("partial scan batch accepted")
	}
	if e := db.View(func(v store.View) error {
		if v.Revision != 2 {
			t.Fatal(v)
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}
