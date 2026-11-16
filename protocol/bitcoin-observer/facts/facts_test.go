package facts

import (
	"bytes"
	"context"
	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"path/filepath"
	"testing"
)

type fixture struct {
	db     *store.Store
	h      *history.History
	index  *registry.Index
	b1, b2 *wire.MsgBlock
	spend  *wire.MsgTx
}

func revision(t *testing.T, db *store.Store) uint64 {
	t.Helper()
	var n uint64
	if e := db.View(func(v store.View) error { n = v.Revision; return nil }); e != nil {
		t.Fatal(e)
	}
	return n
}
func child(parent chainhash.Hash, n uint32, extra ...*wire.MsgTx) *wire.MsgBlock {
	coinbase := chaincfg.RegressionNetParams.GenesisBlock.Transactions[0].Copy()
	coinbase.LockTime = n
	b := &wire.MsgBlock{Header: chaincfg.RegressionNetParams.GenesisBlock.Header, Transactions: append([]*wire.MsgTx{coinbase}, extra...)}
	b.Header.PrevBlock = parent
	b.Header.Nonce = n
	root(b)
	return b
}
func root(b *wire.MsgBlock) {
	tree := blockchain.BuildMerkleTreeStore(btcutil.NewBlock(b).Transactions(), false)
	b.Header.MerkleRoot = *tree[len(tree)-1]
}
func appendBlock(t *testing.T, f *fixture, n uint32, b *wire.MsgBlock) {
	t.Helper()
	var raw bytes.Buffer
	_ = b.Serialize(&raw)
	if _, e := f.h.Append(revision(t, f.db), n, b.BlockHash(), raw.Bytes()); e != nil {
		t.Fatal(e)
	}
}
func setup(t *testing.T) *fixture {
	t.Helper()
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), store.Config{Domain: [32]byte{1}, Limits: store.Limits{MaxRecords: 1000, MaxBytes: 2 << 20, MaxValueBytes: 1 << 16, MaxBatchBytes: 1 << 20, MaxBatchOps: 1000}})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = db.Close() })
	h, e := history.New(db)
	if e != nil {
		t.Fatal(e)
	}
	f := &fixture{db: db, h: h}
	g := chaincfg.RegressionNetParams.GenesisHash
	s1 := append([]byte{0, 20}, bytes.Repeat([]byte{1}, 20)...)
	s2 := append([]byte{0, 20}, bytes.Repeat([]byte{2}, 20)...)
	p := registry.Page{Snapshot: registry.Ref{ChainID: "naxa-test", Network: "regtest", Genesis: g[:], Height: 1, BlockID: bytes.Repeat([]byte{1}, 32), Version: 1, Digest: bytes.Repeat([]byte{2}, 32), ControlDigest: registry.Digest(g[:], [][]byte{s1, s2})}, Controls: [][]byte{s1, s2}, Addresses: []registry.Address{{ID: 1, Recipient: "alice", Script: s1, Status: "Registered", ScanStartBlock: registry.Point{Hash: g[:]}}}, Anchor: registry.Point{Hash: g[:]}, Total: 1}
	f.index, e = registry.NewIndex("naxa-test", p)
	if e != nil {
		t.Fatal(e)
	}
	appendBlock(t, f, 0, chaincfg.RegressionNetParams.GenesisBlock)
	f.b1 = child(*g, 1)
	f.b1.Transactions[0].TxOut[0].PkScript = s1
	root(f.b1)
	appendBlock(t, f, 1, f.b1)
	f.spend = wire.NewMsgTx(2)
	f.spend.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: f.b1.Transactions[0].TxHash(), Index: 0}, []byte{1, 1}, nil))
	f.spend.AddTxOut(wire.NewTxOut(1000, s1))
	f.spend.AddTxOut(wire.NewTxOut(2000, s2))
	f.b2 = child(f.b1.BlockHash(), 2, f.spend)
	appendBlock(t, f, 2, f.b2)
	return f
}
func result(t *testing.T, f *fixture, n int64) *scan.Result {
	t.Helper()
	parent, e := f.h.Hash(context.Background(), n-1)
	if e != nil {
		t.Fatal(e)
	}
	r, e := scan.Read(context.Background(), f.h, f.index, scan.DefaultConfig(), n, &parent)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func stage(t *testing.T, f *fixture, r *scan.Result) {
	t.Helper()
	if _, e := f.db.Update(revision(t, f.db), func(tx *store.Tx) error { return Stage(tx, r) }); e != nil {
		t.Fatal(e)
	}
}

// These structural blocks test persistence, not PoW, maturity or chain validity.
func TestPermanentIdentityAndCurrentPositionsAcrossFork(t *testing.T) {
	f := setup(t)
	stage(t, f, result(t, f, 1))
	old := result(t, f, 2)
	stage(t, f, old)
	g := *chaincfg.RegressionNetParams.GenesisHash
	previous := wire.OutPoint{Hash: f.b1.Transactions[0].TxHash(), Index: 0}
	current, e := Lookup(f.db, g, previous)
	if e != nil || current.SpentBy == nil || current.Position == nil {
		t.Fatal(current, e)
	}
	op := wire.OutPoint{Hash: f.spend.TxHash(), Index: 1}
	before, e := Lookup(f.db, g, op)
	if e != nil || before.Identity == nil || before.Position == nil {
		t.Fatal(before, e)
	}
	if _, e = f.h.Rewind(revision(t, f.db), 2); e != nil {
		t.Fatal(e)
	}
	orphan, e := Lookup(f.db, g, op)
	if e != nil || orphan.Identity == nil || orphan.Position != nil {
		t.Fatal("orphan gained current rights or identity was deleted", orphan, e)
	}
	unspent, e := Lookup(f.db, g, previous)
	if e != nil || unspent.SpentBy != nil {
		t.Fatal(unspent, e)
	}
	alternate := child(f.b1.BlockHash(), 3, f.spend)
	appendBlock(t, f, 2, alternate)
	stage(t, f, result(t, f, 2))
	after, e := Lookup(f.db, g, op)
	if e != nil || after.Identity == nil || after.Position == nil || after.Position.Hash != alternate.BlockHash() || after.Identity.AmountSat != before.Identity.AmountSat {
		t.Fatal(after, e)
	}
	if e = f.db.View(func(v store.View) error {
		found := false
		for _, proof := range old.Evidence {
			if proof.BlockHash != old.Hash {
				continue
			}
			found = true
			b, e := v.Get(positionKey(g, proof.BlockHash, proof.TxIndex, proof.TxID))
			if e != nil {
				return e
			}
			if b == nil {
				t.Fatal("old position proof deleted")
			}
		}
		if !found {
			t.Fatal("fixture lacks an orphan position")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}
func TestForgedEventOrProofRollsBack(t *testing.T) {
	for _, kind := range []string{"amount", "proof"} {
		t.Run(kind, func(t *testing.T) {
			f := setup(t)
			stage(t, f, result(t, f, 1))
			r := result(t, f, 2)
			before := revision(t, f.db)
			if kind == "amount" {
				r.Events[0].AmountSat++
			} else {
				r.Evidence[0].RawTx[0] ^= 1
			}
			if _, e := f.db.Update(before, func(tx *store.Tx) error { return Stage(tx, r) }); e == nil {
				t.Fatal("forged fact accepted")
			}
			if revision(t, f.db) != before {
				t.Fatal("failed facts advanced state")
			}
			seen, e := Lookup(f.db, *chaincfg.RegressionNetParams.GenesisHash, wire.OutPoint{Hash: f.spend.TxHash(), Index: 0})
			if e != nil || seen.Identity != nil {
				t.Fatal(seen, e)
			}
		})
	}
}

// Both admitted custody script forms must survive durable identity recording.
// This does not relax the full block/proof checks performed by Stage.
func TestIdentityAcceptsP2TRAndPreservesImmutableBinding(t *testing.T) {
	f := setup(t)
	g := *chaincfg.RegressionNetParams.GenesisHash
	op := wire.OutPoint{Hash: chainhash.Hash{7}, Index: 2}
	script := append([]byte{0x51, 32}, bytes.Repeat([]byte{3}, 32)...)
	if _, e := f.db.Update(revision(t, f.db), func(tx *store.Tx) error { return stageIdentity(tx, g, op, script, 17000) }); e != nil {
		t.Fatal("P2TR identity rejected", e)
	}
	if _, e := f.db.Update(revision(t, f.db), func(tx *store.Tx) error { return stageIdentity(tx, g, op, script, 17000) }); e != nil {
		t.Fatal("same identity not idempotent", e)
	}
	before := revision(t, f.db)
	if _, e := f.db.Update(before, func(tx *store.Tx) error { return stageIdentity(tx, g, op, script, 17001) }); e == nil {
		t.Fatal("changed amount accepted")
	}
	if revision(t, f.db) != before {
		t.Fatal("failed identity changed revision")
	}
	for i, bad := range [][]byte{nil, {0x51, 32}, append([]byte{0x52, 32}, script[2:]...), append([]byte{0x51, 31}, script[2:]...)} {
		key := wire.OutPoint{Hash: chainhash.Hash{8}, Index: uint32(i)}
		if _, e := f.db.Update(revision(t, f.db), func(tx *store.Tx) error { return stageIdentity(tx, g, key, bad, 1) }); e == nil {
			t.Fatal("malformed script admitted", i)
		}
	}
}
