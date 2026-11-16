package registry

import (
	"bytes"
	"context"
	"errors"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"path/filepath"
	"testing"
)

func TestCompleteCumulativeSnapshotCanSkipUnobservableIntermediateVersions(t *testing.T) {
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), durableConfig())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	p := durablePage()
	for n := byte(2); n <= 3; n++ {
		p.Controls = append(p.Controls, append([]byte{0, 20}, bytes.Repeat([]byte{n}, 20)...))
	}
	p.Snapshot.ControlDigest = Digest(p.Snapshot.Genesis, p.Controls)
	if _, e = InstallSnapshot(db, 0, "naxa-test", p); e != nil {
		t.Fatal(e)
	}
	q := p
	q.Snapshot.Height = 2
	q.Snapshot.Version = 3
	q.Total = 3
	q.Snapshot.BlockID = bytes.Repeat([]byte{3}, 32)
	q.Addresses = append(append([]Address(nil), p.Addresses...), Address{ID: 2, Recipient: "bob", Script: p.Controls[1], Status: "Registered", ScanStartBlock: p.Anchor}, Address{ID: 3, Recipient: "carol", Script: p.Controls[2], Status: "Registered", ScanStartBlock: p.Anchor})
	if _, e = InstallSnapshot(db, 1, "naxa-test", q); e != nil {
		t.Fatal("complete latest state was blocked waiting for an unqueryable intermediate version", e)
	}
	got, e := ReadSnapshot(db, "naxa-test")
	if e != nil || len(got.Jobs) != 3 {
		t.Fatal(got, e)
	}
}

func durableConfig() store.Config {
	return store.Config{Domain: [32]byte{1}, Limits: store.Limits{MaxRecords: 100, MaxBytes: 1 << 20, MaxValueBytes: 1 << 16, MaxBatchBytes: 1 << 18, MaxBatchOps: 100}}
}
func durablePage() Page {
	p := testPage()
	p.Snapshot.Genesis = bytes.Clone(p.Snapshot.Genesis)
	p.Anchor.Hash = bytes.Clone(p.Anchor.Hash)
	p.Addresses[0].ScanStartBlock.Hash = bytes.Clone(p.Addresses[0].ScanStartBlock.Hash)
	p.Tip = Point{Height: 0, Hash: bytes.Clone(p.Anchor.Hash)}
	return p
}
func TestDurableSnapshotJobsAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	db, e := store.Open(path, durableConfig())
	if e != nil {
		t.Fatal(e)
	}
	p := durablePage()
	rev, e := InstallSnapshot(db, 0, "naxa-test", p)
	if e != nil || rev != 1 {
		t.Fatal(rev, e)
	}
	p.Addresses[0].Script[2] ^= 1
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	db, e = store.Open(path, durableConfig())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	got, e := ReadSnapshot(db, "naxa-test")
	if e != nil {
		t.Fatal(e)
	}
	if len(got.Jobs) != 1 || got.Jobs[0].NextHeight != 0 || got.Jobs[0].AnchorProcessed || len(got.Jobs[0].LastHash) != 0 || got.Jobs[0].Status != "Pending" || !bytes.Equal(got.Jobs[0].Script, testPage().Controls[0]) {
		t.Fatal(got)
	}
	if r, e := InstallSnapshot(db, 1, "naxa-test", durablePage()); e != nil || r != 1 {
		t.Fatal("retry was not idempotent", r, e)
	}
	if _, e := InstallSnapshot(db, 0, "naxa-test", durablePage()); !errors.Is(e, store.ErrConflict) {
		t.Fatal(e)
	}
}

func TestDurableInstallRejectsUnsafeTransition(t *testing.T) {
	for _, kind := range []string{"incomplete", "gap", "owner", "controls", "anchor", "height", "tip"} {
		t.Run(kind, func(t *testing.T) {
			db, e := store.Open(filepath.Join(t.TempDir(), "db"), durableConfig())
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			p := durablePage()
			p.Snapshot.Height = 2
			if _, e = InstallSnapshot(db, 0, "naxa-test", p); e != nil {
				t.Fatal(e)
			}
			q := durablePage()
			q.Snapshot.Height = 3
			q.Snapshot.BlockID = bytes.Repeat([]byte{3}, 32)
			switch kind {
			case "incomplete":
				q.Next = []byte{1}
			case "gap":
				q.Snapshot.Version = 3
			case "owner":
				q.Addresses[0].Recipient = "mallory"
			case "controls":
				q.Controls = append(q.Controls, append([]byte{0, 20}, bytes.Repeat([]byte{7}, 20)...))
				q.Snapshot.ControlDigest = Digest(q.Snapshot.Genesis, q.Controls)
			case "anchor":
				q.Anchor.Hash[0] ^= 1
			case "height":
				q.Snapshot.Height = 1
			case "tip":
				q.Tip.Hash = []byte{1}
			}
			if _, e = InstallSnapshot(db, 1, "naxa-test", q); e == nil {
				t.Fatal("unsafe install accepted")
			}
			got, e := ReadSnapshot(db, "naxa-test")
			if e != nil || got.Page.Snapshot.Height != 2 {
				t.Fatal(got, e)
			}
		})
	}
}

func TestDurableAtomicBudgetRollback(t *testing.T) {
	c := durableConfig()
	c.Limits.MaxBatchOps = 1
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), c)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = InstallSnapshot(db, 0, "naxa-test", durablePage()); !errors.Is(e, store.ErrBudget) {
		t.Fatal(e)
	}
	if _, e = ReadSnapshot(db, "naxa-test"); !errors.Is(e, ErrSnapshot) {
		t.Fatal(e)
	}
	if e = db.View(func(v store.View) error {
		if v.Revision != 0 || v.Records != 0 {
			t.Fatal(v)
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}

func TestDurableNewVersionRetainsEvidenceAndIndependentJobs(t *testing.T) {
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), durableConfig())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	p := durablePage()
	second := append([]byte{0, 20}, bytes.Repeat([]byte{2}, 20)...)
	p.Controls = append(p.Controls, second)
	p.Snapshot.ControlDigest = Digest(p.Snapshot.Genesis, p.Controls)
	if _, e = InstallSnapshot(db, 0, "naxa-test", p); e != nil {
		t.Fatal(e)
	}
	var oldKey []byte
	if e = db.View(func(v store.View) error { var e error; oldKey, e = v.Get(activeSnapshotKey); return e }); e != nil {
		t.Fatal(e)
	}
	q := p
	q.Addresses = append(append([]Address(nil), p.Addresses...), Address{ID: 2, Recipient: "bob", Script: second, Status: "Registered", ScanStartBlock: p.Anchor})
	q.Total = 2
	q.Snapshot.Version = 2
	q.Snapshot.Height = 2
	q.Snapshot.BlockID = bytes.Repeat([]byte{3}, 32)
	if _, e = InstallSnapshot(db, 1, "naxa-test", q); e != nil {
		t.Fatal(e)
	}
	got, e := ReadSnapshot(db, "naxa-test")
	if e != nil || len(got.Jobs) != 2 {
		t.Fatal(got, e)
	}
	for _, job := range got.Jobs {
		if job.RegistryVersion != 2 || job.AnchorProcessed || job.Status != "Pending" {
			t.Fatal(job)
		}
	}
	if e = db.View(func(v store.View) error {
		b, e := v.Get(oldKey)
		if e != nil {
			return e
		}
		old, e := decodeSnapshot("naxa-test", b)
		if e != nil || len(old.Jobs) != 1 {
			t.Fatal(old, e)
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	// Even internally well-formed storage must not silently reconstruct a missing
	// immutable bundle from the active pointer and pretend jobs were installed.
	if _, e = db.Update(2, func(tx *store.Tx) error {
		active, e := tx.Get(activeSnapshotKey)
		if e != nil {
			return e
		}
		return tx.Delete(active)
	}); e != nil {
		t.Fatal(e)
	}
	if _, e = ReadSnapshot(db, "naxa-test"); !errors.Is(e, ErrSnapshot) {
		t.Fatal(e)
	}
}

func TestDurableLoadReusesFixedPagination(t *testing.T) {
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), durableConfig())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	p := durablePage()
	p.Next = []byte{1}
	q := p
	q.Next = nil
	q.Addresses = nil
	if _, e = LoadAndInstall(context.Background(), &pageSource{pages: []Page{p, q}}, db, 0, "naxa-test"); e != nil {
		t.Fatal(e)
	}
	p.Snapshot.Height = 2
	q.Snapshot.Height = 3
	if _, e = LoadAndInstall(context.Background(), &pageSource{pages: []Page{p, q}}, db, 1, "naxa-test"); e == nil {
		t.Fatal("mixed pages installed")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = LoadAndInstall(ctx, &pageSource{pages: []Page{durablePage()}}, db, 1, "naxa-test"); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	got, e := ReadSnapshot(db, "naxa-test")
	if e != nil || got.Page.Snapshot.Height != 1 {
		t.Fatal(got, e)
	}
}
