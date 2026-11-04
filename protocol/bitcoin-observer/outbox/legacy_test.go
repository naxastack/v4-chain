package outbox

import (
	"bytes"
	"context"
	"errors"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"testing"
)

func TestLegacyArchivedWithoutTransportOrFakeReceipt(t *testing.T) {
	db := dbForTest(t)
	legacy := item()
	legacy.Kind = ReportHealth
	legacy.Identity = []byte{8}
	if _, err := db.Update(0, func(tx *store.Tx) error { _, e := Stage(tx, "observer", []Item{legacy, item()}); return e }); err != nil {
		t.Fatal(err)
	}
	q, err := New(db, "observer")
	if err != nil {
		t.Fatal(err)
	}
	tr := &transport{}
	if err = q.ProcessOne(context.Background(), tr); !errors.Is(err, ErrObsolete) || tr.sent != 0 {
		t.Fatal(err, tr.sent)
	}
	if err = db.View(func(v store.View) error {
		entry, e := loadEntry(v, 0)
		if e != nil {
			return e
		}
		if entry.Status != "LegacyObsolete" || len(entry.Receipt) != 0 || !entry.Invalidated {
			t.Fatal(entry)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err = q.ProcessOne(context.Background(), tr); err != nil || tr.sent != 1 {
		t.Fatal("legacy blocked header", err, tr.sent)
	}
}

func TestLegacyPolicyMarkerPreservesPayloadAndAdvancesHead(t *testing.T) {
	db := dbForTest(t)
	old := item()
	old.Kind = ReportCoverage
	old.Identity = []byte{3}
	if _, err := db.Update(0, func(tx *store.Tx) error { _, e := Stage(tx, "observer", []Item{old, item()}); return e }); err != nil {
		t.Fatal(err)
	}
	var before []byte
	if err := db.View(func(v store.View) error { var e error; before, e = v.Get(entryKey(0)); return e }); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Update(1, func(tx *store.Tx) error { return ArchiveLegacy(tx, "observer") }); err != nil {
		t.Fatal(err)
	}
	if err := db.View(func(v store.View) error {
		raw, e := v.Get(entryKey(0))
		if e != nil {
			return e
		}
		if !bytes.Equal(raw, before) {
			t.Fatal("historical payload rewritten")
		}
		entry, e := loadEntry(v, 0)
		if e != nil {
			return e
		}
		if entry.Status != "LegacyObsolete" || !entry.Invalidated || len(entry.Receipt) > 0 {
			t.Fatal(entry)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	q, err := New(db, "observer")
	if err != nil {
		t.Fatal(err)
	}
	tr := &transport{}
	if err = q.ProcessOne(context.Background(), tr); err != nil || tr.sent != 1 {
		t.Fatal("legacy marker blocked header", err)
	}
}
