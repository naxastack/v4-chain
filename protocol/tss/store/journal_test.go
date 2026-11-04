package store_test

import (
	"errors"
	"path/filepath"
	"testing"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
)

func TestInterruptedSessionIsTerminalAfterRestart(t *testing.T) {
	home := filepath.Join(t.TempDir(), "A")
	if _, e := store.InitIdentity(home); e != nil {
		t.Fatal(e)
	}
	j, e := store.OpenJournal(home, manifest.DefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	var id, h, k, d [32]byte
	id[0] = 1
	h[0] = 2
	k[0] = 3
	d[0] = 4
	if e := j.ReserveSession(id, h); e != nil {
		t.Fatal(e)
	}
	if e := j.RecordEcho(id, k, d); e != nil {
		t.Fatal(e)
	}
	if e := j.RecordEcho(id, k, d); e != nil {
		t.Fatal(e)
	}
	other := d
	other[0]++
	if e := j.RecordEcho(id, k, other); !errors.Is(e, tss.ErrConflict) {
		t.Fatalf("double echo: %v", e)
	}
	if e := j.Close(); e != nil {
		t.Fatal(e)
	}
	j, e = store.OpenJournal(home, manifest.DefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	recovered, e := j.Recover()
	if e != nil || len(recovered) != 1 {
		t.Fatalf("recover: %v %v", recovered, e)
	}
	if e := j.ReserveSession(id, h); !errors.Is(e, tss.ErrReplay) {
		t.Fatalf("replay: %v", e)
	}
	if e := j.RecordEcho(id, k, d); e == nil {
		t.Fatal("old session signed after recovery")
	}
	id[1] = 1
	if e := j.ReserveSession(id, h); e != nil {
		t.Fatal(e)
	}
	if e := j.Finish(id, store.Completed, store.Summary{Broadcasts: 1}); e != nil {
		t.Fatal(e)
	}
	stats, e := j.Stats()
	if e != nil || stats.Records != 3 || stats.DBBytes > 32<<20 {
		t.Fatalf("stats: %+v %v", stats, e)
	}
}

func TestJournalReservationFailureAndCapacity(t *testing.T) {
	home := filepath.Join(t.TempDir(), "A")
	if _, e := store.InitIdentity(home); e != nil {
		t.Fatal(e)
	}
	l := manifest.DefaultLimits()
	l.JournalRecords = 1
	j, e := store.OpenJournal(home, l)
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	var id, h, k, d [32]byte
	id[0] = 1
	h[0] = 2
	if e := j.ReserveSession(id, h); e != nil {
		t.Fatal(e)
	}
	if e := j.RecordEcho(id, k, d); !errors.Is(e, tss.ErrResource) {
		t.Fatalf("capacity: %v", e)
	}
	if e := j.Finish(id, store.Completed, store.Summary{}); e != nil {
		t.Fatal(e)
	}
	id[0]++
	if e := j.ReserveSession(id, h); !errors.Is(e, tss.ErrResource) {
		t.Fatalf("new session at capacity: %v", e)
	}
	if _, e := store.OpenJournal(home, l); e == nil {
		t.Fatal("exclusive journal lock bypassed")
	}
}
