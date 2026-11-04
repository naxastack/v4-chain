package evidence

import (
	"bytes"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
)

type acceptedTestView struct {
	testHeaders
	tip HeaderView
}

func (v acceptedTestView) AcceptedTip() (HeaderView, error) { return v.tip, nil }

func (w *failWriter) ForEach(p []byte, f func([]byte, []byte) error) error {
	return w.Writer.(kv.Reader).ForEach(p, f)
}

func TestVerifyInclusionAtViewConfirmationBoundary(t *testing.T) {
	req, h, cfg := fixture(t)
	tip := HeaderView{Hash: chainhash.Hash{8}, Height: 2, Canonical: true, Ready: true}
	v := acceptedTestView{h, tip}
	if _, e := VerifyInclusionAtView(req, v, cfg, 2); e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"short", "zero-k", "not-ready", "orphan-tip", "future", "overflow"} {
		t.Run(kind, func(t *testing.T) {
			req, h, cfg := fixture(t)
			local := acceptedTestView{h, tip}
			k := uint32(2)
			switch kind {
			case "short":
				local.tip.Height = 1
			case "zero-k":
				k = 0
			case "not-ready":
				local.tip.Ready = false
			case "orphan-tip":
				local.tip.Canonical = false
			case "future":
				local.tip.Height = 0
			case "overflow":
				local.tip.Height = ^uint32(0)
				head := h[req.BlockHash]
				head.Height = 0
				h[req.BlockHash] = head
				k = ^uint32(0)
			}
			_, e := VerifyInclusionAtView(req, local, cfg, k)
			if kind == "overflow" {
				if e != nil {
					t.Fatal("confirmation arithmetic overflow", e)
				}
			} else if e == nil {
				t.Fatal("invalid confirmation accepted")
			}
		})
	}
}

func TestPositionCandidateReferencesAreBoundedNotExclusive(t *testing.T) {
	req, h, cfg := fixture(t)
	c, e := Verify(req, h, cfg)
	if e != nil {
		t.Fatal(e)
	}
	db, e := leveldb.Open(filepath.Join(t.TempDir(), "db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	limits := Limits{4, 1 << 20, 2}
	if e = db.Update(func(w kv.Writer) error { _, e := StoreCandidate(w, c, limits); return e }); e != nil {
		t.Fatal(e)
	}
	// White-box storage-port test only: not a claim to construct another valid proof.
	second := c
	second.ref.TxID = chainhash.Hash{99}
	if e = db.Update(func(w kv.Writer) error { _, e := StoreCandidate(w, second, limits); return e }); e != nil {
		t.Fatal("first position candidate monopolized slot", e)
	}
	third := c
	third.ref.TxID = chainhash.Hash{100}
	if e = db.Update(func(w kv.Writer) error { _, e := StoreCandidate(w, third, limits); return e }); !errors.Is(e, ErrBudget) {
		t.Fatal(e)
	}
	if e = db.View(func(r kv.Reader) error {
		raw, e := r.Get(positionKey(c.ref))
		if e != nil {
			return e
		}
		ids, e := decodePosition(raw, 2, limits.MaxPositionRefs)
		if e != nil || len(ids) != 2 {
			t.Fatal(ids, e)
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}

func TestEvidenceSnapshotRoundTripAndFullAudit(t *testing.T) {
	req, h, cfg := fixture(t)
	c, e := Verify(req, h, cfg)
	if e != nil {
		t.Fatal(e)
	}
	db, e := leveldb.Open(filepath.Join(t.TempDir(), "source"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	limits := Limits{4, 1 << 20, 4}
	if e = db.Update(func(w kv.Writer) error { _, e := StoreCandidate(w, c, limits); return e }); e != nil {
		t.Fatal(e)
	}
	var raw []byte
	if e = db.View(func(r kv.Reader) error { var e error; raw, e = Export(r, h, cfg, limits); return e }); e != nil {
		t.Fatal(e)
	}
	if e = ValidateSnapshot(raw, h, cfg, limits); e != nil {
		t.Fatal(e)
	}
	target, e := leveldb.Open(filepath.Join(t.TempDir(), "target"))
	if e != nil {
		t.Fatal(e)
	}
	defer target.Close()
	if e = target.Update(func(w kv.Writer) error { return Import(w, raw, h, cfg, limits) }); e != nil {
		t.Fatal(e)
	}
	if e = target.View(func(r kv.Reader) error {
		out, e := Export(r, h, cfg, limits)
		if e != nil {
			return e
		}
		if !bytes.Equal(out, raw) {
			t.Fatal("noncanonical round trip")
		}
		got, found, e := LoadCandidate(r, h, cfg, c.Ref())
		if !found || got.currentVerified {
			t.Fatal("snapshot grants current authority")
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
	if e = target.Update(func(w kv.Writer) error { return Import(w, raw, h, cfg, limits) }); e == nil {
		t.Fatal("import overwrote nonempty target")
	}
	// A valid queried candidate does not hide an unrelated corrupt namespace key.
	if e = db.Update(func(w kv.Writer) error { return w.Put([]byte("btc/evidence/v1/unknown"), []byte{1}) }); e != nil {
		t.Fatal(e)
	}
	if e = db.View(func(r kv.Reader) error { _, e := Export(r, h, cfg, limits); return e }); e == nil {
		t.Fatal("unrelated corrupt key ignored")
	}
	if e = ValidateSnapshot(append(bytes.Clone(raw), 0), h, cfg, limits); e == nil {
		t.Fatal("trailing snapshot accepted")
	}
}

func TestSnapshotAuditPreservesOrphansAndImportRollsBack(t *testing.T) {
	req, h, cfg := fixture(t)
	c, e := Verify(req, h, cfg)
	if e != nil {
		t.Fatal(e)
	}
	db, e := leveldb.Open(filepath.Join(t.TempDir(), "source"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	limits := Limits{4, 1 << 20, 4}
	if e = db.Update(func(w kv.Writer) error { _, e := StoreCandidate(w, c, limits); return e }); e != nil {
		t.Fatal(e)
	}
	head := h[req.BlockHash]
	head.Canonical = false
	head.Ready = false
	h[req.BlockHash] = head
	var raw []byte
	if e = db.View(func(r kv.Reader) error { var e error; raw, e = Export(r, h, cfg, limits); return e }); e != nil {
		t.Fatal(e)
	}
	dst, e := leveldb.Open(filepath.Join(t.TempDir(), "dst"))
	if e != nil {
		t.Fatal(e)
	}
	defer dst.Close()
	if e = dst.Update(func(w kv.Writer) error { return Import(&failWriter{Writer: w, at: 3}, raw, h, cfg, limits) }); e == nil {
		t.Fatal("write error ignored")
	}
	if e = dst.View(func(r kv.Reader) error {
		return r.ForEach([]byte("btc/evidence/"), func(_, _ []byte) error { t.Fatal("partial import"); return nil })
	}); e != nil {
		t.Fatal(e)
	}
}

func TestSnapshotRejectsDamagedIndicesAndCounters(t *testing.T) {
	req, h, cfg := fixture(t)
	c, e := Verify(req, h, cfg)
	if e != nil {
		t.Fatal(e)
	}
	limits := Limits{4, 1 << 20, 4}
	original := memoryImage{}
	if _, e = StoreCandidate(original, c, limits); e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"counter", "bytes", "position", "refs", "extra", "duplicate-index"} {
		t.Run(kind, func(t *testing.T) {
			m := memoryImage{}
			for k, v := range original {
				m[k] = bytes.Clone(v)
			}
			var meta metadata
			_ = decode(m[string(metaKey)], &meta)
			switch kind {
			case "counter":
				meta.Records++
			case "bytes":
				meta.Bytes++
			case "position":
				delete(m, string(positionKey(c.ref)))
			case "refs":
				delete(m, string(outrefKey(c.ref)))
			case "extra":
				m["btc/evidence/v1/unrelated"] = []byte{1}
			case "duplicate-index":
				m[string(positionKey(c.ref))], _ = json.Marshal([]chainhash.Hash{c.ref.TxID, c.ref.TxID})
			}
			m[string(metaKey)], _ = json.Marshal(meta)
			raw, e := encodeImage(m)
			if e != nil {
				t.Fatal(e)
			}
			if e = ValidateSnapshot(raw, h, cfg, limits); e == nil {
				t.Fatal("corrupt snapshot accepted")
			}
		})
	}
}

func TestLegacyMigrationIsExplicitAuditedAndEmptyTargetOnly(t *testing.T) {
	req, h, cfg := fixture(t)
	c, e := Verify(req, h, cfg)
	if e != nil {
		t.Fatal(e)
	}
	limits := Limits{4, 1 << 20, 4}
	old := memoryImage{}
	if _, e = StoreCandidate(old, c, limits); e != nil {
		t.Fatal(e)
	}
	var meta metadata
	_ = decode(old[string(metaKey)], &meta)
	meta.Format = 1
	meta.Bytes = 0
	old[string(positionKey(c.ref))] = bytes.Clone(c.ref.TxID[:])
	old[string(bindingKey)] = []byte{1}
	for k, v := range old {
		if k != string(metaKey) && k != string(bindingKey) {
			meta.Bytes += uint64(len(k) + len(v))
		}
	}
	old[string(metaKey)], _ = json.Marshal(meta)
	raw, e := Export(old, h, cfg, limits)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = StoreCandidate(old, c, limits); !errors.Is(e, ErrMigrationRequired) {
		t.Fatal("implicit legacy rewrite", e)
	}
	if e = Import(memoryImage{}, raw, h, cfg, limits); !errors.Is(e, ErrMigrationRequired) {
		t.Fatal(e)
	}
	next := memoryImage{}
	if e = MigrateLegacySnapshot(next, raw, h, cfg, limits); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(old[string(bindingKey)], []byte{1}) || !bytes.Equal(next[string(bindingKey)], []byte{2}) {
		t.Fatal("bad migration binding")
	}
	if _, e = StoreCandidate(next, c, limits); e != nil {
		t.Fatal(e)
	}
	if e = MigrateLegacySnapshot(next, raw, h, cfg, limits); e == nil {
		t.Fatal("migration overwrote target")
	}
}

func TestImportDetectsEarlierWritesInSameTransaction(t *testing.T) {
	_, h, cfg := fixture(t)
	limits := Limits{4, 1 << 20, 4}
	raw, e := Export(memoryImage{}, h, cfg, limits)
	if e != nil {
		t.Fatal(e)
	}
	db, e := leveldb.Open(filepath.Join(t.TempDir(), "db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	e = db.Update(func(w kv.Writer) error {
		if e := w.Put([]byte("btc/evidence/v1/unrelated"), []byte{1}); e != nil {
			return e
		}
		return Import(w, raw, h, cfg, limits)
	})
	if !errors.Is(e, ErrState) {
		t.Fatal("staged namespace was treated as empty", e)
	}
}
