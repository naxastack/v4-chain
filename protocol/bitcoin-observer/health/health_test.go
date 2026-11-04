package health

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/certification"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

type fakeSource struct {
	ready                  bool
	wrong                  bool
	hashCalls, statusCalls int
	loseReady, forkLater   bool
	cancel                 context.CancelFunc
}

func (s *fakeSource) Status(ctx context.Context) (p2psource.Status, error) {
	s.statusCalls++
	if e := ctx.Err(); e != nil {
		return p2psource.Status{}, e
	}
	return p2psource.Status{Genesis: *chaincfg.RegressionNetParams.GenesisHash, Ready: s.ready && !(s.loseReady && s.statusCalls > 1)}, nil
}
func (s *fakeSource) Hash(ctx context.Context, _ int64) (chainhash.Hash, error) {
	s.hashCalls++
	if s.cancel != nil {
		s.cancel()
	}
	if e := ctx.Err(); e != nil {
		return chainhash.Hash{}, e
	}
	g := *chaincfg.RegressionNetParams.GenesisHash
	if s.wrong || (s.forkLater && s.hashCalls > 1) {
		g[0] ^= 1
	}
	return g, nil
}
func (s *fakeSource) Block(context.Context, chainhash.Hash) ([]byte, error) {
	return nil, errors.New("health must not fetch a block")
}
func page(h uint64) registry.Page {
	g := chaincfg.RegressionNetParams.GenesisHash
	s := append([]byte{0, 20}, bytes.Repeat([]byte{1}, 20)...)
	return registry.Page{Snapshot: registry.Ref{ChainID: "naxa-test", Network: "regtest", Genesis: bytes.Clone(g[:]), Height: h, BlockID: bytes.Repeat([]byte{byte(h)}, 32), Version: 0, Digest: bytes.Repeat([]byte{2}, 32), ControlDigest: registry.Digest(g[:], [][]byte{s})}, Anchor: registry.Point{Hash: bytes.Clone(g[:])}, Tip: registry.Point{Hash: bytes.Clone(g[:])}, Controls: [][]byte{s}}
}
func setup(t *testing.T, ops uint32) (*store.Store, *history.History) {
	t.Helper()
	cfg := store.Config{Domain: [32]byte{1}, Limits: store.Limits{MaxRecords: 1000, MaxBytes: 4 << 20, MaxValueBytes: 1 << 20, MaxBatchBytes: 2 << 20, MaxBatchOps: ops}}
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = db.Close() })
	h, e := history.New(db)
	if e != nil {
		t.Fatal(e)
	}
	var raw bytes.Buffer
	_ = chaincfg.RegressionNetParams.GenesisBlock.Serialize(&raw)
	if _, e = h.Append(0, 0, *chaincfg.RegressionNetParams.GenesisHash, raw.Bytes()); e != nil {
		t.Fatal(e)
	}
	if _, e = registry.InstallSnapshot(db, 1, "naxa-test", page(1)); e != nil {
		t.Fatal(e)
	}
	return db, h
}
func revision(t *testing.T, db *store.Store) uint64 {
	t.Helper()
	var n uint64
	if e := db.View(func(v store.View) error { n = v.Revision; return nil }); e != nil {
		t.Fatal(e)
	}
	return n
}
func TestHealthReadinessCadenceAndEpoch(t *testing.T) {
	db, h := setup(t, 100)
	s := &fakeSource{}
	w := Worker{DB: db, History: h, Source: s, Chain: "naxa-test", Account: "observer"}
	before := revision(t, db)
	if _, e := w.Step(context.Background()); !errors.Is(e, ErrNotReady) {
		t.Fatal(e)
	}
	if revision(t, db) != before || s.hashCalls != 0 {
		t.Fatal("offline health advanced")
	}
	s.ready = true
	s.wrong = true
	if _, e := w.Step(context.Background()); !errors.Is(e, ErrNotReady) {
		t.Fatal(e)
	}
	if revision(t, db) != before {
		t.Fatal("wrong branch advanced")
	}
	s.wrong = false
	p, e := w.Step(context.Background())
	if e != nil || !p.Queued || p.MinimumReceivedHeight != 1 {
		t.Fatal(p, e)
	}
	before = revision(t, db)
	p, e = w.Step(context.Background())
	if e != nil || p.Queued || revision(t, db) != before {
		t.Fatal("same observation refreshed", p, e)
	}
	for _, height := range []uint64{20, 21, 99, 100} {
		if _, e = registry.InstallSnapshot(db, revision(t, db), "naxa-test", page(height)); e != nil {
			t.Fatal(e)
		}
		p, e = w.Step(context.Background())
		want := height != 20
		if e != nil || p.Queued != want {
			t.Fatal(height, p, e)
		}
	}
	// Old pending health remains as invalidated history; epoch 1 is new work,
	// even though only one committed block passed since the epoch-0 observation.
	if e = db.View(func(v store.View) error {
		b, e := v.Get([]byte("outbox/v1/entry/0000000000"))
		if e != nil {
			return e
		}
		var entry struct {
			Item        outbox.Item
			Invalidated bool
		}
		if e = json.Unmarshal(b, &entry); e != nil {
			return e
		}
		if !entry.Invalidated {
			t.Fatal("old health not retired")
		}
		invalid, e := certification.InvalidatedBy(entry.Item, map[chainhash.Hash]bool{*chaincfg.RegressionNetParams.GenesisHash: true}, nil)
		if e != nil || !invalid {
			t.Fatal("health fork invalidation", invalid, e)
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}
func TestHealthAtomicBudgetAndCancellation(t *testing.T) {
	db, h := setup(t, 2)
	s := &fakeSource{ready: true}
	w := Worker{DB: db, History: h, Source: s, Chain: "naxa-test", Account: "observer"}
	before := revision(t, db)
	if _, e := w.Step(context.Background()); !errors.Is(e, store.ErrBudget) {
		t.Fatal(e)
	}
	if revision(t, db) != before {
		t.Fatal("partial health commit")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	if _, e := w.Step(ctx); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if revision(t, db) != before {
		t.Fatal("cancelled health committed")
	}
}
func TestHealthMissingWorkAndInvalidatedRetry(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(map[bool]string{false: "invalidated", true: "missing"}[missing], func(t *testing.T) {
			db, h := setup(t, 100)
			w := Worker{DB: db, History: h, Source: &fakeSource{ready: true}, Chain: "naxa-test", Account: "observer"}
			if _, e := w.Step(context.Background()); e != nil {
				t.Fatal(e)
			}
			if _, e := db.Update(revision(t, db), func(tx *store.Tx) error {
				if missing {
					return tx.Delete([]byte("outbox/v1/entry/0000000000"))
				}
				return outbox.Invalidate(tx, "observer", func(item outbox.Item) (bool, error) { return item.Kind == outbox.ReportHealth, nil })
			}); e != nil {
				t.Fatal(e)
			}
			p, e := w.Step(context.Background())
			if missing {
				if e == nil {
					t.Fatal("lost queued work counted as completed cadence", p)
				}
			} else if e != nil || !p.Queued {
				t.Fatal("invalidated work not reactivated", p, e)
			}
		})
	}
}
func TestHealthRechecksReadySelectionBeforeCommit(t *testing.T) {
	for _, fork := range []bool{false, true} {
		t.Run(map[bool]string{false: "lost_peer", true: "changed_selection"}[fork], func(t *testing.T) {
			db, h := setup(t, 100)
			s := &fakeSource{ready: true, loseReady: !fork, forkLater: fork}
			w := Worker{DB: db, History: h, Source: s, Chain: "naxa-test", Account: "observer"}
			before := revision(t, db)
			if _, e := w.Step(context.Background()); !errors.Is(e, ErrNotReady) {
				t.Fatal(e)
			}
			if revision(t, db) != before {
				t.Fatal("stale readiness committed")
			}
		})
	}
}
func TestHealthFenceStopsBeforeSourceIO(t *testing.T) {
	db, h := setup(t, 100)
	s := &fakeSource{ready: true}
	w := Worker{DB: db, History: h, Source: s, Chain: "naxa-test", Account: "observer"}
	before := revision(t, db)
	if _, e := db.Update(before, func(tx *store.Tx) error { return safety.Require(tx, "fixture recovery fence", before) }); e != nil {
		t.Fatal(e)
	}
	if _, e := w.Step(context.Background()); !errors.Is(e, safety.ErrRequired) {
		t.Fatal(e)
	}
	if s.statusCalls != 0 || s.hashCalls != 0 {
		t.Fatal("fenced worker touched source")
	}
}
