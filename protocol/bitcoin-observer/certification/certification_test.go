package certification

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/backfill"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	canonical "github.com/dydxprotocol/v4-chain/protocol/bitcoin/observation"
	w "github.com/dydxprotocol/v4-chain/protocol/bitcoin/observation/wire"
	"path/filepath"
	"testing"
)

func setup(t *testing.T) *Worker { return setupLimit(t, 1000) }

// Historical manifests are checked as audit data, never transmitted as votes.
func archivedCoverage(t *testing.T, db *store.Store) []outbox.Item {
	t.Helper()
	var items []outbox.Item
	if err := db.View(func(v store.View) error {
		for n := 0; n < 4096; n++ {
			raw, e := v.Get([]byte(fmt.Sprintf("outbox/v1/entry/%010d", n)))
			if e != nil {
				return e
			}
			if raw == nil {
				break
			}
			var entry struct {
				Item   outbox.Item
				Status string
			}
			if e = json.Unmarshal(raw, &entry); e != nil {
				return e
			}
			if entry.Status == "LegacyObsolete" && entry.Item.Kind == outbox.CoverageBatch {
				items = append(items, entry.Item)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return items
}
func setupLimit(t *testing.T, ops uint32) *Worker {
	return setupLimitAt(t, ops, filepath.Join(t.TempDir(), "db"))
}

func setupLimitAt(t *testing.T, ops uint32, path string) *Worker {
	t.Helper()
	db, e := store.Open(path, store.Config{Domain: [32]byte{1}, Limits: store.Limits{MaxRecords: 1000, MaxBytes: 2 << 20, MaxValueBytes: 1 << 16, MaxBatchBytes: 1 << 20, MaxBatchOps: ops}})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = db.Close() })
	g := chaincfg.RegressionNetParams.GenesisHash
	s := append([]byte{0, 20}, bytes.Repeat([]byte{1}, 20)...)
	controls := [][]byte{s, append([]byte{0, 20}, bytes.Repeat([]byte{2}, 20)...), append([]byte{0, 20}, bytes.Repeat([]byte{3}, 20)...)}
	p := registry.Page{Snapshot: registry.Ref{ChainID: "naxa-test", Network: "regtest", Genesis: g[:], Height: 1, BlockID: bytes.Repeat([]byte{1}, 32), Version: 1, Digest: bytes.Repeat([]byte{2}, 32), ControlDigest: registry.Digest(g[:], controls)}, Controls: controls, Addresses: []registry.Address{{ID: 1, Recipient: "alice", Script: s, Status: "Registered", ScanStartBlock: registry.Point{Hash: g[:]}}}, Anchor: registry.Point{Hash: g[:]}, Tip: registry.Point{Hash: g[:]}, Total: 1}
	if _, e = registry.InstallSnapshot(db, 0, "naxa-test", p); e != nil {
		t.Fatal(e)
	}
	h, e := history.New(db)
	if e != nil {
		t.Fatal(e)
	}
	var raw bytes.Buffer
	_ = chaincfg.RegressionNetParams.GenesisBlock.Serialize(&raw)
	if _, e = h.Append(1, 0, *g, raw.Bytes()); e != nil {
		t.Fatal(e)
	}
	b := backfill.Worker{DB: db, History: h, Chain: "naxa-test"}
	if _, e = b.Step(context.Background()); e != nil {
		t.Fatal(e)
	}
	return &Worker{DB: db, History: h, Chain: "naxa-test", Account: "observer", Observer: "observer", HeaderBase: registry.Point{Hash: g[:]}, RuleVersion: 1}
}

type transport struct{ items []outbox.Item }

func (f *transport) Check(context.Context, outbox.Item) error { return nil }
func (f *transport) Receipt(context.Context, outbox.Item) ([]byte, bool, error) {
	return nil, false, nil
}
func (f *transport) Submit(_ context.Context, v outbox.Item) ([]byte, error) {
	f.items = append(f.items, v)
	return []byte("fixture-only"), nil
}
func TestEpochReassemblyAndSupersededQueue(t *testing.T) {
	worker := setup(t)
	first, e := worker.Step(context.Background())
	if e != nil || !first.Done || first.NextHeight != 1 {
		t.Fatal(first, e)
	}
	again, e := worker.Step(context.Background())
	if e != nil || again != first {
		t.Fatal(again, e)
	}
	worker.Epoch = 1
	second, e := worker.Step(context.Background())
	if e != nil || second.Stream == first.Stream || !second.Done {
		t.Fatal(second, e)
	}
	q, e := outbox.New(worker.DB, "observer")
	if e != nil {
		t.Fatal(e)
	}
	tr := &transport{}
	for n := 0; n < 10; n++ {
		e = q.ProcessOne(context.Background(), tr)
		if errors.Is(e, outbox.ErrEmpty) {
			break
		}
		if e != nil && !errors.Is(e, outbox.ErrObsolete) {
			t.Fatal(e)
		}
	}
	if len(tr.items) != 1 {
		t.Fatal("old domain submitted or shared header duplicated", len(tr.items))
	}
	for _, v := range archivedCoverage(t, worker.DB) {
		if v.Kind == outbox.CoverageBatch {
			var payload BatchWork
			if e = json.Unmarshal(v.Payload, &payload); e != nil {
				t.Fatal(e)
			}
			var scope w.ScopePayload
			var manifest w.ManifestPayload
			if e = canonical.CheckCanonical(payload.Scope, &scope); e != nil {
				t.Fatal(e)
			}
			if e = canonical.CheckCanonical(payload.Manifest, &manifest); e != nil {
				t.Fatal(e)
			}
			if scope.ObserverEpoch != 1 || len(scope.PreviousScopeId) != 0 || len(manifest.Events) != 0 {
				t.Fatal(scope, manifest)
			}
		}
	}
}
func TestConfigurationFailsBeforeAssembly(t *testing.T) {
	worker := setup(t)
	worker.RuleVersion = 2
	if _, e := worker.Step(context.Background()); e == nil {
		t.Fatal("runtime rule change allowed")
	}
	worker.RuleVersion = 1
	worker.Observer = "another"
	if _, e := worker.Step(context.Background()); e == nil {
		t.Fatal("another report identity allowed")
	}
}

func revision(t *testing.T, db *store.Store) uint64 {
	t.Helper()
	var n uint64
	if e := db.View(func(v store.View) error { n = v.Revision; return nil }); e != nil {
		t.Fatal(e)
	}
	return n
}
func nextBlock(parent chainhash.Hash, n uint32, txs ...*wire.MsgTx) *wire.MsgBlock {
	coinbase := chaincfg.RegressionNetParams.GenesisBlock.Transactions[0].Copy()
	coinbase.LockTime = n
	b := &wire.MsgBlock{Header: chaincfg.RegressionNetParams.GenesisBlock.Header, Transactions: append([]*wire.MsgTx{coinbase}, txs...)}
	b.Header.PrevBlock = parent
	b.Header.Nonce = n
	tree := blockchain.BuildMerkleTreeStore(btcutil.NewBlock(b).Transactions(), false)
	b.Header.MerkleRoot = *tree[len(tree)-1]
	return b
}
func saveBlock(t *testing.T, v *Worker, b *wire.MsgBlock, height uint32) {
	t.Helper()
	var raw bytes.Buffer
	if e := b.Serialize(&raw); e != nil {
		t.Fatal(e)
	}
	if _, e := v.History.Append(revision(t, v.DB), height, b.BlockHash(), raw.Bytes()); e != nil {
		t.Fatal(e)
	}
}

// Structural blocks intentionally are not PoW/UTXO validation evidence. They
// exercise complete input/output persistence, proof sharing and canonical order.
func TestMultiUserThirteenOutputsSpendAndSharedEvidence(t *testing.T) {
	v := setup(t)
	saved, e := registry.ReadSnapshot(v.DB, v.Chain)
	if e != nil {
		t.Fatal(e)
	}
	p := saved.Page
	b1 := nextBlock(*chaincfg.RegressionNetParams.GenesisHash, 1)
	b1.Transactions[0].TxOut[0].PkScript = p.Controls[0]
	b1.Header.MerkleRoot = b1.Transactions[0].TxHash()
	saveBlock(t, v, b1, 1)
	spend := wire.NewMsgTx(2)
	spend.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: b1.Transactions[0].TxHash(), Index: 0}, []byte{1, 1}, nil))
	for n := 0; n < 13; n++ {
		which := n % 2
		if n == 12 {
			which = 2
		}
		spend.AddTxOut(wire.NewTxOut(1000, p.Controls[which]))
	}
	b2 := nextBlock(b1.BlockHash(), 2, spend)
	saveBlock(t, v, b2, 2)
	tipHash := b2.BlockHash()
	p.Snapshot.Height = 2
	p.Snapshot.BlockID = bytes.Repeat([]byte{4}, 32)
	p.Snapshot.Version = 2
	p.Snapshot.Digest = bytes.Repeat([]byte{5}, 32)
	p.Total = 2
	p.Tip = registry.Point{Height: 2, Hash: bytes.Clone(tipHash[:])}
	p.Addresses = append(p.Addresses, registry.Address{ID: 2, Recipient: "bob", Script: p.Controls[1], Status: "Registered", ScanStartBlock: p.Anchor})
	if _, e = registry.InstallSnapshot(v.DB, revision(t, v.DB), v.Chain, p); e != nil {
		t.Fatal(e)
	}
	back := backfill.Worker{DB: v.DB, History: v.History, Chain: v.Chain}
	for n := 0; n < 3; n++ {
		if _, e = back.Step(context.Background()); e != nil {
			t.Fatal(e)
		}
	}
	fact, e := backfill.ReadFact(v.DB, p, 2)
	if e != nil || len(fact.Events) != 14 {
		t.Fatal(len(fact.Events), e)
	}
	if fact.Events[len(fact.Events)-1].RegistrationID != 0 {
		t.Fatal("unregistered controlled output lost its isolation")
	}
	for n := 0; n < 3; n++ {
		if _, e = v.Step(context.Background()); e != nil {
			t.Fatal(e)
		}
	}
	q, e := outbox.New(v.DB, v.Account)
	if e != nil {
		t.Fatal(e)
	}
	tr := &transport{}
	for n := 0; n < 30; n++ {
		e = q.ProcessOne(context.Background(), tr)
		if errors.Is(e, outbox.ErrEmpty) {
			break
		}
		if e != nil && !errors.Is(e, outbox.ErrObsolete) {
			t.Fatal(e)
		}
	}
	var previous []byte
	coverage, proofs := 0, 0
	for _, item := range append(tr.items, archivedCoverage(t, v.DB)...) {
		if item.Kind == outbox.TxEvidence {
			proofs++
		}
		if item.Kind != outbox.CoverageBatch {
			continue
		}
		var batch BatchWork
		if e = json.Unmarshal(item.Payload, &batch); e != nil {
			t.Fatal(e)
		}
		var scope w.ScopePayload
		var manifest w.ManifestPayload
		if e = canonical.CheckCanonical(batch.Scope, &scope); e != nil {
			t.Fatal(e)
		}
		if e = canonical.CheckCanonical(batch.Manifest, &manifest); e != nil {
			t.Fatal(e)
		}
		if scope.Block.Height != uint32(coverage) || !bytes.Equal(previous, scope.PreviousScopeId) {
			t.Fatal("scope chain discontinuity", scope)
		}
		if coverage == 2 && (len(manifest.Events) != 14 || manifest.Events[0].Kind != 0) {
			t.Fatal("partial or wrongly ordered manifest", manifest)
		}
		id := digest("naxa/btc/phase1/scope/v1", batch.Scope)
		previous = append([]byte(nil), id[:]...)
		coverage++
	}
	if coverage != 3 || proofs != 2 {
		t.Fatal("missing batch or duplicated shared prevout evidence", coverage, proofs)
	}
}

func TestCandidateQueueAndCursorRollbackTogether(t *testing.T) {
	v := setupLimit(t, 9)
	before := revision(t, v.DB)
	if _, e := v.Step(context.Background()); !errors.Is(e, store.ErrBudget) {
		t.Fatal(e)
	}
	if after := revision(t, v.DB); after != before {
		t.Fatal("failed queue advanced revision", after, before)
	}
	q, e := outbox.New(v.DB, v.Account)
	if e != nil {
		t.Fatal(e)
	}
	if e = q.ProcessOne(context.Background(), &transport{}); !errors.Is(e, outbox.ErrEmpty) {
		t.Fatal("partial queue survived", e)
	}
	if e = v.DB.View(func(r store.View) error {
		b, e := r.Get(activeKey)
		if e != nil {
			return e
		}
		if b != nil {
			t.Fatal("partial active stream survived")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}
