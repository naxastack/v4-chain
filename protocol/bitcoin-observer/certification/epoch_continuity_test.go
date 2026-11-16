package certification

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	"github.com/dydxprotocol/v4-chain/bitcoin-observer/backfill"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

func TestEvidenceOnlyStreamSurvivesEpochChange(t *testing.T) {
	w := setup(t)
	w.EvidenceOnly, w.Epoch = true, 7
	first, err := w.Step(context.Background())
	if err != nil || !first.Done {
		t.Fatal(first, err)
	}
	w.Epoch = 8
	second, err := w.Step(context.Background())
	if err != nil || second != first {
		t.Fatalf("evidence-only progress restarted at an obsolete observer epoch: first=%+v second=%+v error=%v", first, second, err)
	}
}

func TestEvidenceOnlyKeepsExistingActiveStream(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing")
	w := setupLimitAt(t, 1000, path)
	// Both a superseded epoch-zero job and an active nonzero job exist on disk.
	if _, err := w.Step(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.Epoch = 4
	active, err := w.Step(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// Close and reopen the same actual LevelDB, including superseded jobs.
	config := store.Config{Domain: [32]byte{1}, Limits: store.Limits{MaxRecords: 1000, MaxBytes: 2 << 20, MaxValueBytes: 1 << 16, MaxBatchBytes: 1 << 20, MaxBatchOps: 1000}}
	if err := w.DB.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(path, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	h, err := history.New(db)
	if err != nil {
		t.Fatal(err)
	}
	reopened := *w
	reopened.DB, reopened.History = db, h
	reopened.EvidenceOnly, reopened.Epoch = true, 99
	after, err := reopened.Step(context.Background())
	if err != nil || after != active {
		t.Fatalf("existing active progress was reset/resurrected: active=%+v after=%+v error=%v", active, after, err)
	}
}

func TestEvidenceOnlyRejectsCorruptActiveIdentity(t *testing.T) {
	w := setup(t)
	w.EvidenceOnly = true
	if _, err := w.Step(context.Background()); err != nil {
		t.Fatal(err)
	}
	var rev uint64
	if err := w.DB.View(func(v store.View) error { rev = v.Revision; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := w.DB.Update(rev, func(tx *store.Tx) error { return tx.Put(activeKey, bytes.Repeat([]byte{42}, 32)) }); err != nil {
		t.Fatal(err)
	}
	if err := w.DB.View(func(v store.View) error { rev = v.Revision; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Step(context.Background()); err == nil {
		t.Fatal("unbacked active identity accepted")
	}
	if err := w.DB.View(func(v store.View) error {
		if v.Revision != rev {
			t.Fatal("failed audit wrote state")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestEvidenceOnlyDoesNotReuseDifferentRegistryDomain(t *testing.T) {
	w := setup(t)
	w.EvidenceOnly, w.Epoch = true, 7
	first, err := w.Step(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	saved, err := registry.ReadSnapshot(w.DB, w.Chain)
	if err != nil {
		t.Fatal(err)
	}
	page := saved.Page
	page.Snapshot.Version, page.Snapshot.Height = 2, 2
	page.Snapshot.BlockID, page.Snapshot.Digest = bytes.Repeat([]byte{3}, 32), bytes.Repeat([]byte{4}, 32)
	page.Addresses = append(page.Addresses, registry.Address{ID: 2, Recipient: "bob", Script: bytes.Clone(page.Controls[1]), Status: "Registered", ScanStartBlock: page.Anchor})
	page.Total = 2
	var rev uint64
	if err = w.DB.View(func(v store.View) error { rev = v.Revision; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err = registry.InstallSnapshot(w.DB, rev, w.Chain, page); err != nil {
		t.Fatal(err)
	}
	b := backfill.Worker{DB: w.DB, History: w.History, Chain: w.Chain}
	if _, err = b.Step(context.Background()); err != nil {
		t.Fatal(err)
	}
	second, err := w.Step(context.Background())
	if err != nil || !second.Done || second.Stream == first.Stream {
		t.Fatal("different registration domain reused stale work", second, err)
	}
}
