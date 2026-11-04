package registry

import (
	"bytes"
	"errors"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
)

func TestSnapshotPagesAndChanges(t *testing.T) {
	s, c, b := fixture(t)
	initRegistry(t, s, c)
	empty, e := Capture(s)
	if e != nil {
		t.Fatal(e)
	}
	p, e := empty.Page("snapshot", []byte("block-one"), 0, 0, 1, nil)
	if e != nil || len(p.Records) != 0 || p.Total != 0 || len(p.Next) != 0 {
		t.Fatal(p, e)
	}
	for _, v := range c.Entries {
		r, e := Request(s, c.ChainID, v.Recipient, b)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = Finalize(s, c.ChainID, "generator", r.Record.RequestID, v, b, head(), 1, true); e != nil {
			t.Fatal(e)
		}
	}
	x, e := Capture(s)
	if e != nil {
		t.Fatal(e)
	}
	first, e := x.Page("snapshot", []byte("block-two"), 0, 2, 1, nil)
	if e != nil || first.Total != 2 || len(first.Records) != 1 || len(first.Next) == 0 {
		t.Fatal(first, e)
	}
	second, e := x.Page("snapshot", []byte("block-two"), 0, 2, 1, first.Next)
	if e != nil || len(second.Records) != 1 || len(second.Next) != 0 || second.Records[0].Registration.ID != 2 {
		t.Fatal(second, e)
	}
	for _, kind := range []string{"domain", "limit", "kind", "range", "tamper", "large"} {
		t.Run(kind, func(t *testing.T) {
			domain := []byte("block-two")
			limit := uint64(1)
			purpose := "snapshot"
			after := uint64(0)
			cursor := bytes.Clone(first.Next)
			switch kind {
			case "domain":
				domain = []byte("other-block")
			case "limit":
				limit = 2
			case "kind":
				purpose = "changes"
			case "range":
				after = 1
			case "tamper":
				cursor[len(cursor)-2] ^= 1
			case "large":
				cursor = make([]byte, 1025)
			}
			if _, e := x.Page(purpose, domain, after, 2, limit, cursor); !errors.Is(e, ErrSnapshot) {
				t.Fatal("cursor accepted", e)
			}
		})
	}
	changes, e := x.Page("changes", []byte("block-two"), 1, 2, 50, nil)
	if e != nil || changes.Total != 1 || changes.Records[0].Registration.ID != 2 {
		t.Fatal(changes, e)
	}
	if _, e = x.Page("changes", nil, 0, 3, 1, nil); !errors.Is(e, ErrGap) {
		t.Fatal(e)
	}
	if _, e = x.Page("snapshot", nil, 0, 2, 51, nil); !errors.Is(e, ErrSnapshot) {
		t.Fatal(e)
	}
	if _, e = Reconcile(s, func(Point) (bool, error) { return false, nil }); e != nil {
		t.Fatal(e)
	}
	disputed, e := Capture(s)
	if e != nil || bytes.Equal(x.Digest, disputed.Digest) {
		t.Fatal("dispute not committed to snapshot", e)
	}
	if _, e = disputed.Page("snapshot", []byte("block-two"), 0, 2, 1, first.Next); !errors.Is(e, ErrSnapshot) {
		t.Fatal("stale safety snapshot accepted", e)
	}
	if !disputed.Records[0].Registration.Disputed {
		t.Fatal("missing dispute")
	}
	// A previously captured view is immutable even after the underlying state changes.
	if x.Records[0].Registration.Disputed {
		t.Fatal("old snapshot mutated")
	}
	if _, e = disputed.Lookup(c.Entries[0].Script); e != nil {
		t.Fatal(e)
	}
}

func TestSnapshotCorruptionAndNoCandidate(t *testing.T) {
	s, c, b := fixture(t)
	initRegistry(t, s, c)
	Request(s, c.ChainID, c.Entries[0].Recipient, b)
	x, e := Capture(s)
	if e != nil {
		t.Fatal(e)
	}
	if len(x.Records) != 0 || len(x.Config.ControlScripts) != 3 {
		t.Fatal("candidate included or control scope omitted")
	}
	if r, e := x.Lookup(c.Entries[0].Script); e != nil || r.Record != nil {
		t.Fatal("pending owner leaked", e)
	}
	Finalize(s, c.ChainID, "generator", 1, c.Entries[0], b, head(), 1, true)
	s.Update(func(w kv.Writer) error { return w.Delete(requestKey(1)) })
	if _, e = Capture(s); e == nil {
		t.Fatal("broken registry exported")
	}
}

func TestSnapshotCursorSurvivesDatabaseReopen(t *testing.T) {
	_, c, b := fixture(t)
	path := t.TempDir()
	s, e := leveldb.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	initRegistry(t, s, c)
	for _, v := range c.Entries {
		if _, e = Request(s, c.ChainID, v.Recipient, b); e != nil {
			t.Fatal(e)
		}
	}
	// Finalize in reverse request order. Pagination follows registration IDs.
	for i := len(c.Entries) - 1; i >= 0; i-- {
		if _, e = Finalize(s, c.ChainID, "generator", uint64(i+1), c.Entries[i], b, head(), 1, true); e != nil {
			t.Fatal(e)
		}
	}
	before, e := Capture(s)
	if e != nil {
		t.Fatal(e)
	}
	first, e := before.Page("snapshot", []byte("committed-block"), 0, 2, 1, nil)
	if e != nil || first.Records[0].Entry.Recipient != c.Entries[1].Recipient {
		t.Fatal(first, e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = leveldb.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	after, e := Capture(s)
	if e != nil || !bytes.Equal(before.Digest, after.Digest) {
		t.Fatal("restart changed snapshot", e)
	}
	second, e := after.Page("snapshot", []byte("committed-block"), 0, 2, 1, first.Next)
	if e != nil || len(second.Records) != 1 || second.Records[0].Entry.Recipient != c.Entries[0].Recipient || len(second.Next) != 0 {
		t.Fatal(second, e)
	}
}
