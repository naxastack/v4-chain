package reorg

import (
	"bytes"
	"context"
	"errors"
	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/backfill"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/certification"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/facts"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"path/filepath"
	"testing"
)

type source struct {
	hashes []chainhash.Hash
	raw    map[chainhash.Hash][]byte
	fail   bool
}

func (s *source) Hash(ctx context.Context, n int64) (chainhash.Hash, error) {
	if e := ctx.Err(); e != nil {
		return chainhash.Hash{}, e
	}
	if s.fail || n < 0 || n >= int64(len(s.hashes)) {
		return chainhash.Hash{}, errors.New("source unavailable")
	}
	return s.hashes[n], nil
}
func (s *source) Block(_ context.Context, h chainhash.Hash) ([]byte, error) {
	if data, ok := s.raw[h]; ok {
		return bytes.Clone(data), nil
	}
	return nil, errors.New("missing full block")
}

type transport struct{ items []outbox.Item }

func (*transport) Check(context.Context, outbox.Item) error                   { return nil }
func (*transport) Receipt(context.Context, outbox.Item) ([]byte, bool, error) { return nil, false, nil }
func (t *transport) Submit(_ context.Context, v outbox.Item) ([]byte, error) {
	t.items = append(t.items, v)
	return []byte("fixture receipt, not chain acceptance"), nil
}

type fixture struct {
	db             *store.Store
	path           string
	h              *history.History
	back           *backfill.Worker
	cert           *certification.Worker
	s              *source
	page           registry.Page
	old, alternate *wire.MsgBlock
	spend          *wire.MsgTx
}

func config() store.Config {
	return store.Config{Domain: [32]byte{1}, Limits: store.Limits{MaxRecords: 2000, MaxBytes: 8 << 20, MaxValueBytes: 512 << 10, MaxBatchBytes: 4 << 20, MaxBatchOps: 1000}}
}
func revision(t *testing.T, db *store.Store) uint64 {
	t.Helper()
	var r uint64
	if e := db.View(func(v store.View) error { r = v.Revision; return nil }); e != nil {
		t.Fatal(e)
	}
	return r
}
func root(b *wire.MsgBlock) {
	tree := blockchain.BuildMerkleTreeStore(btcutil.NewBlock(b).Transactions(), false)
	b.Header.MerkleRoot = *tree[len(tree)-1]
}
func child(parent chainhash.Hash, n uint32, extra ...*wire.MsgTx) *wire.MsgBlock {
	cb := chaincfg.RegressionNetParams.GenesisBlock.Transactions[0].Copy()
	cb.LockTime = n
	b := &wire.MsgBlock{Header: chaincfg.RegressionNetParams.GenesisBlock.Header, Transactions: append([]*wire.MsgTx{cb}, extra...)}
	b.Header.PrevBlock = parent
	b.Header.Nonce = n
	root(b)
	return b
}
func raw(t *testing.T, b *wire.MsgBlock) []byte {
	t.Helper()
	var data bytes.Buffer
	if e := b.Serialize(&data); e != nil {
		t.Fatal(e)
	}
	return data.Bytes()
}
func drain(t *testing.T, db *store.Store) *transport {
	t.Helper()
	q, e := outbox.New(db, "observer")
	if e != nil {
		t.Fatal(e)
	}
	tr := &transport{}
	for n := 0; n < 100; n++ {
		e = q.ProcessOne(context.Background(), tr)
		if errors.Is(e, outbox.ErrEmpty) {
			return tr
		}
		if errors.Is(e, outbox.ErrObsolete) {
			// Legacy work is archived, never acknowledged or submitted.
			continue
		}
		if e != nil {
			t.Fatal(e)
		}
	}
	t.Fatal("queue did not drain")
	return tr
}
func setup(t *testing.T) *fixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "db")
	db, e := store.Open(path, config())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = db.Close() })
	h, e := history.New(db)
	if e != nil {
		t.Fatal(e)
	}
	g := chaincfg.RegressionNetParams.GenesisHash
	s1 := append([]byte{0, 20}, bytes.Repeat([]byte{1}, 20)...)
	s2 := append([]byte{0, 20}, bytes.Repeat([]byte{2}, 20)...)
	b1 := child(*g, 1)
	b1.Transactions[0].TxOut[0].PkScript = s1
	root(b1)
	spend := wire.NewMsgTx(2)
	spend.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: b1.Transactions[0].TxHash(), Index: 0}, []byte{1, 1}, nil))
	spend.AddTxOut(wire.NewTxOut(1000, s1))
	spend.AddTxOut(wire.NewTxOut(2000, s2))
	old := child(b1.BlockHash(), 2, spend)
	alternate := child(b1.BlockHash(), 3, spend)
	oldHash := old.BlockHash()
	p := registry.Page{Snapshot: registry.Ref{ChainID: "naxa-test", Network: "regtest", Genesis: g[:], Height: 1, BlockID: bytes.Repeat([]byte{1}, 32), Version: 1, Digest: bytes.Repeat([]byte{2}, 32), ControlDigest: registry.Digest(g[:], [][]byte{s1, s2})}, Controls: [][]byte{s1, s2}, Addresses: []registry.Address{{ID: 1, Recipient: "alice", Script: s1, Status: "Registered", ScanStartBlock: registry.Point{Hash: g[:]}}}, Anchor: registry.Point{Hash: g[:]}, Tip: registry.Point{Height: 2, Hash: oldHash[:]}, Total: 1}
	if _, e = registry.InstallSnapshot(db, 0, "naxa-test", p); e != nil {
		t.Fatal(e)
	}
	for n, b := range []*wire.MsgBlock{chaincfg.RegressionNetParams.GenesisBlock, b1, old} {
		if _, e = h.Append(revision(t, db), uint32(n), b.BlockHash(), raw(t, b)); e != nil {
			t.Fatal(e)
		}
	}
	back := &backfill.Worker{DB: db, History: h, Chain: "naxa-test"}
	cert := &certification.Worker{DB: db, History: h, Chain: "naxa-test", Account: "observer", Observer: "observer", HeaderBase: p.Anchor, RuleVersion: 1}
	for n := 0; n < 3; n++ {
		if _, e = back.Step(context.Background()); e != nil {
			t.Fatal(e)
		}
		if _, e = cert.Step(context.Background()); e != nil {
			t.Fatal(e)
		}
	}
	drain(t, db)
	source := &source{hashes: []chainhash.Hash{*g, b1.BlockHash(), alternate.BlockHash()}, raw: map[chainhash.Hash][]byte{alternate.BlockHash(): raw(t, alternate)}}
	p.Snapshot.Height = 2
	p.Snapshot.BlockID = bytes.Repeat([]byte{3}, 32)
	newHash := alternate.BlockHash()
	p.Tip = registry.Point{Height: 2, Hash: newHash[:]}
	if _, e = registry.InstallSnapshot(db, revision(t, db), "naxa-test", p); e != nil {
		t.Fatal(e)
	}
	return &fixture{db: db, path: path, h: h, back: back, cert: cert, s: source, page: p, old: old, alternate: alternate, spend: spend}
}

// Synthetic blocks/fake receipts exercise local atomic recovery only.
func TestAtomicForkRecoveryPreservesIdentityAndReceipts(t *testing.T) {
	f := setup(t)
	c := Coordinator{DB: f.db, Source: f.s, Chain: "naxa-test", Account: "observer", MaxDepth: 4}
	result, e := c.Recover(context.Background(), f.page.Tip)
	if e != nil || !result.Changed || result.Next != 2 {
		t.Fatal(result, e)
	}
	observed, e := facts.Lookup(f.db, *chaincfg.RegressionNetParams.GenesisHash, wire.OutPoint{Hash: f.spend.TxHash(), Index: 0})
	if e != nil || observed.Identity == nil || observed.Position != nil {
		t.Fatal(observed, e)
	}
	if _, e = f.h.Extend(context.Background(), f.s); e != nil {
		t.Fatal(e)
	}
	p, e := f.back.Step(context.Background())
	if e != nil || !p.Done || p.NextHeight != 3 {
		t.Fatal(p, e)
	}
	if _, e = f.cert.Step(context.Background()); e != nil {
		t.Fatal(e)
	}
	tr := drain(t, f.db)
	if len(tr.items) != 2 {
		t.Fatal("old work revived or shared prefix resubmitted", len(tr.items))
	}
	for _, item := range tr.items {
		if item.Kind != outbox.Header && item.Kind != outbox.TxEvidence {
			t.Fatal("legacy work submitted", item.Kind)
		}
	}
	observed, e = facts.Lookup(f.db, *chaincfg.RegressionNetParams.GenesisHash, wire.OutPoint{Hash: f.spend.TxHash(), Index: 0})
	if e != nil || observed.Position == nil || observed.Position.Hash != f.alternate.BlockHash() {
		t.Fatal(observed, e)
	}
	if _, e = f.h.Block(context.Background(), f.old.BlockHash()); e != nil {
		t.Fatal("old raw evidence removed", e)
	}
	if _, e = history.New(f.db); e != nil {
		t.Fatal(e)
	}
	if _, e = outbox.New(f.db, "observer"); e != nil {
		t.Fatal(e)
	}
}
func TestRecoveryFailureCannotPartiallyRewind(t *testing.T) {
	f := setup(t)
	before := revision(t, f.db)
	c := Coordinator{DB: f.db, Source: f.s, Chain: "naxa-test", Account: "observer", MaxDepth: 4, beforeCommit: func(*store.Tx) error { return errors.New("injected late batch failure") }}
	if _, e := c.Recover(context.Background(), f.page.Tip); e == nil {
		t.Fatal("injected failure ignored")
	}
	if revision(t, f.db) != before {
		t.Fatal("failed recovery changed revision")
	}
	if next, e := f.h.Next(); e != nil || next != 3 {
		t.Fatal(next, e)
	}
	observed, e := facts.Lookup(f.db, *chaincfg.RegressionNetParams.GenesisHash, wire.OutPoint{Hash: f.spend.TxHash(), Index: 0})
	if e != nil || observed.Position == nil || observed.Position.Hash != f.old.BlockHash() {
		t.Fatal("partial pointer rewind", observed, e)
	}
}
func TestDepthFenceBlocksAllBusinessWork(t *testing.T) {
	f := setup(t)
	c := Coordinator{DB: f.db, Source: f.s, Chain: "naxa-test", Account: "observer", MaxDepth: 1}
	if _, e := c.Recover(context.Background(), f.page.Tip); !errors.Is(e, safety.ErrRequired) {
		t.Fatal(e)
	}
	if _, e := f.back.Step(context.Background()); !errors.Is(e, safety.ErrRequired) {
		t.Fatal(e)
	}
	if _, e := f.cert.Step(context.Background()); !errors.Is(e, safety.ErrRequired) {
		t.Fatal(e)
	}
	q, e := outbox.New(f.db, "observer")
	if e != nil {
		t.Fatal(e)
	}
	if e = q.ProcessOne(context.Background(), &transport{}); !errors.Is(e, safety.ErrRequired) {
		t.Fatal(e)
	}
	if next, e := f.h.Next(); e != nil || next != 3 {
		t.Fatal("depth failure silently truncated evidence", next, e)
	}
	if e = f.db.Close(); e != nil {
		t.Fatal(e)
	}
	reopened, e := store.Open(f.path, config())
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	if e = reopened.View(func(v store.View) error { return safety.Check(v) }); !errors.Is(e, safety.ErrRequired) {
		t.Fatal("fence lost across reopen", e)
	}
}

func TestAlignmentAndTransientFailureDoNotRewrite(t *testing.T) {
	f := setup(t)
	before := revision(t, f.db)
	c := Coordinator{DB: f.db, Source: f.s, Chain: "naxa-test", Account: "observer", MaxDepth: 4}
	f.s.fail = true
	if _, e := c.Recover(context.Background(), f.page.Tip); e == nil {
		t.Fatal("source failure ignored")
	}
	f.s.fail = false
	f.s.hashes[2] = f.old.BlockHash()
	oldHash := f.old.BlockHash()
	if _, e := c.Recover(context.Background(), registry.Point{Height: 2, Hash: oldHash[:]}); !errors.Is(e, ErrNotAligned) {
		t.Fatal(e)
	}
	if revision(t, f.db) != before {
		t.Fatal("unaligned views rewrote watermarks")
	}
	f.s.hashes[2] = f.alternate.BlockHash()
	if result, e := c.Recover(context.Background(), f.page.Tip); e != nil || !result.Changed {
		t.Fatal(result, e)
	}
}

func TestRecoveredFactsAndCursorsSurviveReopen(t *testing.T) {
	f := setup(t)
	c := Coordinator{DB: f.db, Source: f.s, Chain: "naxa-test", Account: "observer", MaxDepth: 4}
	if _, e := c.Recover(context.Background(), f.page.Tip); e != nil {
		t.Fatal(e)
	}
	if _, e := f.h.Extend(context.Background(), f.s); e != nil {
		t.Fatal(e)
	}
	if _, e := f.back.Step(context.Background()); e != nil {
		t.Fatal(e)
	}
	if _, e := f.cert.Step(context.Background()); e != nil {
		t.Fatal(e)
	}
	drain(t, f.db)
	if e := f.db.Close(); e != nil {
		t.Fatal(e)
	}
	db, e := store.Open(f.path, config())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	h, e := history.New(db)
	if e != nil {
		t.Fatal(e)
	}
	back := backfill.Worker{DB: db, History: h, Chain: "naxa-test"}
	if p, e := back.Step(context.Background()); e != nil || !p.Done || p.NextHeight != 3 {
		t.Fatal(p, e)
	}
	f.cert.DB = db
	f.cert.History = h
	if p, e := f.cert.Step(context.Background()); e != nil || !p.Done {
		t.Fatal(p, e)
	}
	q, e := outbox.New(db, "observer")
	if e != nil {
		t.Fatal(e)
	}
	if e = q.ProcessOne(context.Background(), &transport{}); !errors.Is(e, outbox.ErrEmpty) {
		t.Fatal(e)
	}
	view, e := facts.Lookup(db, *chaincfg.RegressionNetParams.GenesisHash, wire.OutPoint{Hash: f.spend.TxHash(), Index: 0})
	if e != nil || view.Position == nil || view.Position.Hash != f.alternate.BlockHash() {
		t.Fatal(view, e)
	}
}
