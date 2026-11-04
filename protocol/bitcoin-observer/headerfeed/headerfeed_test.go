package headerfeed

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

type source struct {
	hashCalls int
	changed   bool
	onBlock   func()
}

func (s *source) Hash(ctx context.Context, n int64) (chainhash.Hash, error) {
	s.hashCalls++
	if e := ctx.Err(); e != nil {
		return chainhash.Hash{}, e
	}
	if n != 0 {
		return chainhash.Hash{}, errors.New("unavailable")
	}
	g := *chaincfg.RegressionNetParams.GenesisHash
	if s.changed {
		g[0] ^= 1
	}
	return g, nil
}
func TestMissingPublicationCursorIsNotANewEmptyJob(t *testing.T) {
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), config(100))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := &source{}
	w := Worker{DB: db, Source: s, Account: "observer"}
	if _, e = w.Step(context.Background(), target()); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Update(rev(t, db), func(tx *store.Tx) error { return tx.Delete(prefixKey) }); e != nil {
		t.Fatal(e)
	}
	if _, e = w.Step(context.Background(), target()); e == nil {
		t.Fatal("lost cursor silently rebuilt as empty")
	}
}
func TestDamagedPublicationMetadataFailsBeforeSourceIO(t *testing.T) {
	for _, damage := range []string{"empty-prefix", "missing-binding", "wrong-binding"} {
		t.Run(damage, func(t *testing.T) {
			db, e := store.Open(filepath.Join(t.TempDir(), "db"), config(100))
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			s := &source{}
			w := Worker{DB: db, Source: s, Account: "observer"}
			if _, e = w.Step(context.Background(), target()); e != nil {
				t.Fatal(e)
			}
			_, e = db.Update(rev(t, db), func(tx *store.Tx) error {
				switch damage {
				case "empty-prefix":
					return tx.Put(prefixKey, []byte(`{"Format":1,"Hashes":[]}`))
				case "missing-binding":
					return tx.Delete(bindingKey)
				default:
					return tx.Put(bindingKey, []byte("other"))
				}
			})
			if e != nil {
				t.Fatal(e)
			}
			before, calls := rev(t, db), s.hashCalls
			if _, e = w.Step(context.Background(), target()); !errors.Is(e, ErrState) {
				t.Fatal("damaged metadata accepted", e)
			}
			if s.hashCalls != calls || rev(t, db) != before {
				t.Fatal("damaged state performed source I/O or committed")
			}
		})
	}
}
func (s *source) Block(context.Context, chainhash.Hash) ([]byte, error) {
	var b bytes.Buffer
	_ = chaincfg.RegressionNetParams.GenesisBlock.Serialize(&b)
	if s.onBlock != nil {
		s.onBlock()
	}
	return b.Bytes(), nil
}
func config(ops uint32) store.Config {
	return store.Config{Domain: [32]byte{1}, Limits: store.Limits{MaxRecords: 1000, MaxBytes: 4 << 20, MaxValueBytes: 1 << 20, MaxBatchBytes: 2 << 20, MaxBatchOps: ops}}
}
func target() registry.Point {
	g := chaincfg.RegressionNetParams.GenesisHash
	return registry.Point{Hash: bytes.Clone(g[:])}
}
func rev(t *testing.T, db *store.Store) uint64 {
	t.Helper()
	var r uint64
	if e := db.View(func(v store.View) error { r = v.Revision; return nil }); e != nil {
		t.Fatal(e)
	}
	return r
}
func TestAtomicPublicationWithoutBusinessSelection(t *testing.T) {
	for _, ops := range []uint32{2, 100} {
		t.Run(map[uint32]string{2: "rollback", 100: "commit"}[ops], func(t *testing.T) {
			db, e := store.Open(filepath.Join(t.TempDir(), "db"), config(ops))
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			s := &source{}
			w := Worker{DB: db, Source: s, Account: "observer"}
			p, e := w.Step(context.Background(), target())
			if ops == 2 {
				if !errors.Is(e, store.ErrBudget) || rev(t, db) != 0 {
					t.Fatal(p, e)
				}
				return
			}
			if e != nil || !p.Done || p.Next != 1 {
				t.Fatal(p, e)
			}
			h, e := history.New(db)
			if e != nil {
				t.Fatal(e)
			}
			if n, e := h.Next(); e != nil || n != 0 {
				t.Fatal("publication became business selection", n, e)
			}
			before := rev(t, db)
			p, e = w.Step(context.Background(), target())
			if e != nil || !p.Done || rev(t, db) != before {
				t.Fatal("stable publication is not idempotent", p, e)
			}
			if e = db.View(func(v store.View) error {
				raw, e := history.ReadBlockFrom(v, *chaincfg.RegressionNetParams.GenesisHash)
				if e != nil {
					return e
				}
				item, e := outbox.HeaderItem(*chaincfg.RegressionNetParams.GenesisHash, 0, *chaincfg.RegressionNetParams.GenesisHash, raw[:80])
				if e != nil {
					return e
				}
				_, e = outbox.CheckWorkFrom(v, "observer", item)
				return e
			}); e != nil {
				t.Fatal(e)
			}
		})
	}
}
func TestChangedSelectionDoesNotCommit(t *testing.T) {
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), config(100))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := &source{}
	s.onBlock = func() { s.changed = true }
	w := Worker{DB: db, Source: s, Account: "observer"}
	if _, e = w.Step(context.Background(), target()); e == nil {
		t.Fatal("changed capture committed")
	}
	if rev(t, db) != 0 {
		t.Fatal("partial publication")
	}
}
func TestReopenAuditsWorkAndReactivatesInvalidatedHeader(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	db, e := store.Open(path, config(100))
	if e != nil {
		t.Fatal(e)
	}
	w := Worker{DB: db, Source: &source{}, Account: "observer"}
	if _, e = w.Step(context.Background(), target()); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Update(rev(t, db), func(tx *store.Tx) error {
		return outbox.Invalidate(tx, "observer", func(outbox.Item) (bool, error) { return true, nil })
	}); e != nil {
		t.Fatal(e)
	}
	_ = db.Close()
	db, e = store.Open(path, config(100))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	w.DB = db
	if p, e := w.Step(context.Background(), target()); e != nil || !p.Done {
		t.Fatal(p, e)
	}
	if _, e = db.Update(rev(t, db), func(tx *store.Tx) error { return tx.Delete([]byte("outbox/v1/entry/0000000000")) }); e != nil {
		t.Fatal(e)
	}
	if _, e = w.Step(context.Background(), target()); e == nil {
		t.Fatal("missing work silently treated as published")
	}
}
