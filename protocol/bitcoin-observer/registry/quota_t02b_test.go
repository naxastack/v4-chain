package registry

import (
	"context"
	"errors"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
	"path/filepath"
	"testing"
)

func TestT02BRegistryBudgetRollbackAndResume(t *testing.T) {
	ctx := context.Background()
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), durableConfig())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	encode := func(b []byte) (string, error) { return string(b), nil }
	tiny := DefaultRegistryLimits()
	tiny.MaxBytes = 256
	idx, e := NewRegistryDBWithLimits(db, encode, tiny)
	if e != nil {
		t.Fatal(e)
	}
	ref := emptyWireRef(t)
	var before, after uint64
	db.View(func(v store.View) error { before = v.Revision; return nil })
	if _, e = idx.BeginInstall(ctx, ref, nil); !errors.Is(e, ErrLocalBudget) || !errors.Is(e, store.ErrBudget) {
		t.Fatal(e)
	}
	db.View(func(v store.View) error { after = v.Revision; return nil })
	if before != after {
		t.Fatal("failed installation advanced DB", before, after)
	}
	idx, e = NewRegistryDB(db, encode)
	if e != nil {
		t.Fatal(e)
	}
	id, e := idx.BeginInstall(ctx, ref, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = idx.Activate(ctx, id); e != nil {
		t.Fatal(e)
	}
	// Decreasing only the local index budget must not label intact rows corrupt.
	smaller, e := NewRegistryDBWithLimits(db, encode, tiny)
	if e != nil {
		t.Fatal(e)
	}
	pin, e := smaller.OpenActive(ctx)
	if e != nil {
		t.Fatal("intact DB rejected as corrupt", e)
	}
	pin.Close()
	ref.NaxaHeight++
	ref.SnapshotDigest, e = rw.SnapshotDigest(ref)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = smaller.BeginInstall(ctx, ref, nil); !errors.Is(e, ErrLocalBudget) {
		t.Fatal(e)
	}
	if _, e = idx.BeginInstall(ctx, ref, nil); e != nil {
		t.Fatal("larger budget could not resume", e)
	}
}

func TestT02BCorruptPendingCounterIsNotBudgetWait(t *testing.T) {
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), durableConfig())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	idx, e := NewRegistryDB(db, func(b []byte) (string, error) { return string(b), nil })
	if e != nil {
		t.Fatal(e)
	}
	// Simulate a corrupted persisted scheduler counter, not a lowered byte budget.
	if e = idx.update(context.Background(), func(tx *registryTx) error { tx.usage.Pending = 17; return nil }); e != nil {
		t.Fatal(e)
	}
	if e = idx.update(context.Background(), func(*registryTx) error { return nil }); !errors.Is(e, store.ErrCorrupt) {
		t.Fatal("invalid pending counter accepted", e)
	}
}
