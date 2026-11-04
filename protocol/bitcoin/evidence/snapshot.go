package evidence

import (
	"bytes"
	"encoding/json"
	"errors"
	"sort"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

const MaxSnapshotBytes = 64 << 20
const maxSnapshotEntries = 3*4096 + 2

var evidencePrefix = []byte("btc/evidence/")

type snapshotEntry struct{ Key, Value []byte }
type snapshotImage struct {
	Format  uint32
	Entries []snapshotEntry
}
type memoryImage map[string][]byte

func (m memoryImage) Get(k []byte) ([]byte, error) { return bytes.Clone(m[string(k)]), nil }
func (m memoryImage) Put(k, v []byte) error        { m[string(k)] = bytes.Clone(v); return nil }
func (m memoryImage) Delete(k []byte) error        { delete(m, string(k)); return nil }
func (m memoryImage) ForEach(p []byte, f func([]byte, []byte) error) error {
	keys := make([]string, 0, len(m))
	for k := range m {
		if bytes.HasPrefix([]byte(k), p) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		if e := f([]byte(k), bytes.Clone(m[k])); e != nil {
			return e
		}
	}
	return nil
}

// capture bounds the complete namespace, including unexpected keys. A caller
// must supply one stable host view and an authenticated historical header view.
func capture(r kv.Reader, limits Limits) (memoryImage, error) {
	if r == nil || limits.validate() != nil {
		return nil, ErrConfig
	}
	out := memoryImage{}
	size := uint64(0)
	e := r.ForEach(evidencePrefix, func(k, v []byte) error {
		size += uint64(len(k)) + uint64(len(v))
		if len(k) > 256 || len(v) == 0 || len(v) > 1<<20 || size > limits.MaxBytes+(1<<20) || len(out) >= maxSnapshotEntries {
			return ErrBudget
		}
		if !bytes.HasPrefix(k, evidencePrefix) {
			return ErrState
		}
		if _, exists := out[string(k)]; exists {
			return ErrState
		}
		out[string(k)] = bytes.Clone(v)
		return nil
	})
	return out, e
}

// audit compares every index entry with all verified historical candidates,
// checks exact logical byte accounting, and rejects dangling/unknown keys.
func audit(m memoryImage, h HeaderReader, cfg Config, limits Limits) error {
	if cfg.Validate() != nil || limits.validate() != nil || h == nil {
		return ErrConfig
	}
	if len(m) == 0 {
		return nil
	}
	var meta metadata
	if decode(m[string(metaKey)], &meta) != nil || (meta.Format != 1 && meta.Format != 2) ||
		meta.Config != cfg || meta.Limits != limits || !bytes.Equal(m[string(bindingKey)], []byte{byte(meta.Format)}) ||
		meta.Records == 0 || meta.Records > limits.MaxRecords || meta.Bytes == 0 || meta.Bytes > limits.MaxBytes {
		return ErrState
	}
	positions := map[string][]chainhash.Hash{}
	refs := map[string][]Ref{}
	consumed := map[string]bool{string(metaKey): true, string(bindingKey): true}
	count := uint64(0)
	size := uint64(0)
	for k, v := range m {
		if k != string(metaKey) && k != string(bindingKey) {
			size += uint64(len(k) + len(v))
		}
		if !bytes.HasPrefix([]byte(k), []byte("btc/evidence/v1/item/")) {
			continue
		}
		var rec record
		if decode(v, &rec) != nil || rec.Format != 1 {
			return ErrState
		}
		c, e := verify(rec.Request, h, cfg, false)
		if e != nil || c.head.Height != rec.Height || !bytes.Equal(candidateKey(c.ref), []byte(k)) {
			return errors.Join(ErrState, e)
		}
		if _, found, e := LoadCandidate(m, h, cfg, c.ref); e != nil || !found {
			return errors.Join(ErrState, e)
		}
		p := string(positionKey(c.ref))
		positions[p] = append(positions[p], c.ref.TxID)
		o := string(outrefKey(c.ref))
		refs[o] = append(refs[o], c.ref)
		consumed[k] = true
		count++
	}
	if count != meta.Records || size != meta.Bytes {
		return ErrState
	}
	for k, want := range positions {
		got, e := decodePosition(m[k], meta.Format, limits.MaxPositionRefs)
		if e != nil || len(got) != len(want) {
			return ErrState
		}
		for _, id := range want {
			if !hasPosition(got, id) {
				return ErrState
			}
		}
		consumed[k] = true
	}
	for k, want := range refs {
		var got []Ref
		if decode(m[k], &got) != nil || len(got) != len(want) || uint64(len(got)) > uint64(limits.MaxPositionRefs) {
			return ErrState
		}
		seen := map[Ref]bool{}
		for _, r := range got {
			seen[r] = true
		}
		if len(seen) != len(got) {
			return ErrState
		}
		for _, r := range want {
			if !seen[r] {
				return ErrState
			}
		}
		consumed[k] = true
	}
	if len(consumed) != len(m) {
		return ErrState
	}
	return nil
}

func encodeImage(m memoryImage) ([]byte, error) {
	image := snapshotImage{Format: 1, Entries: make([]snapshotEntry, 0, len(m))}
	if e := m.ForEach(evidencePrefix, func(k, v []byte) error { image.Entries = append(image.Entries, snapshotEntry{k, v}); return nil }); e != nil {
		return nil, e
	}
	raw, e := json.Marshal(image)
	if len(raw) > MaxSnapshotBytes {
		return nil, ErrBudget
	}
	return raw, e
}

func decodeImage(raw []byte) (memoryImage, error) {
	if len(raw) == 0 || len(raw) > MaxSnapshotBytes {
		return nil, ErrBudget
	}
	// Stream entries so a small-entry attack cannot allocate an unbounded slice.
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	token, e := d.Token()
	if e != nil || token != json.Delim('{') {
		return nil, ErrState
	}
	key, e := d.Token()
	if e != nil || key != "Format" {
		return nil, ErrState
	}
	var format uint32
	if d.Decode(&format) != nil || format != 1 {
		return nil, ErrState
	}
	key, e = d.Token()
	if e != nil || key != "Entries" {
		return nil, ErrState
	}
	token, e = d.Token()
	if e != nil || token != json.Delim('[') {
		return nil, ErrState
	}
	m := memoryImage{}
	last := []byte(nil)
	size := uint64(0)
	for d.More() {
		if len(m) >= maxSnapshotEntries {
			return nil, ErrBudget
		}
		var entry snapshotEntry
		if d.Decode(&entry) != nil || len(entry.Key) > 256 || len(entry.Value) == 0 || len(entry.Value) > 1<<20 ||
			!bytes.HasPrefix(entry.Key, evidencePrefix) || (last != nil && bytes.Compare(last, entry.Key) >= 0) {
			return nil, ErrState
		}
		size += uint64(len(entry.Key) + len(entry.Value))
		if size > 33<<20 {
			return nil, ErrBudget
		}
		m[string(entry.Key)] = entry.Value
		last = entry.Key
	}
	token, e = d.Token()
	if e != nil || token != json.Delim(']') {
		return nil, ErrState
	}
	token, e = d.Token()
	if e != nil || token != json.Delim('}') {
		return nil, ErrState
	}
	if d.More() {
		return nil, ErrState
	}
	// Requiring canonical JSON also rejects duplicate fields and trailing values.
	canonical, e := encodeImage(m)
	if e != nil || !bytes.Equal(raw, canonical) {
		return nil, ErrState
	}
	return m, nil
}

// Export audits the entire namespace, not just a queried candidate. Orphans
// remain audit data and do not gain current or issuance authority on restore.
func Export(r kv.Reader, h HeaderReader, cfg Config, limits Limits) ([]byte, error) {
	m, e := capture(r, limits)
	if e != nil {
		return nil, e
	}
	if e = audit(m, h, cfg, limits); e != nil {
		return nil, e
	}
	return encodeImage(m)
}
func ValidateSnapshot(raw []byte, h HeaderReader, cfg Config, limits Limits) error {
	m, e := decodeImage(raw)
	if e != nil {
		return e
	}
	return audit(m, h, cfg, limits)
}

func install(tx kv.Writer, m memoryImage) error {
	// The optional prefix reader MUST include this transaction's staged writes.
	r, ok := tx.(interface {
		ForEach([]byte, func([]byte, []byte) error) error
	})
	if !ok {
		return ErrConfig
	}
	for _, k := range [][]byte{metaKey, bindingKey} {
		v, e := tx.Get(k)
		if e != nil {
			return e
		}
		if v != nil {
			return ErrState
		}
	}
	if e := r.ForEach(evidencePrefix, func(_, _ []byte) error { return ErrState }); e != nil {
		return e
	}
	return m.ForEach(evidencePrefix, tx.Put)
}

// Import requires an empty evidence namespace in the caller's atomic writable
// snapshot. It never deletes, overwrites, or silently migrates existing state.
func Import(tx kv.Writer, raw []byte, h HeaderReader, cfg Config, limits Limits) error {
	if tx == nil {
		return ErrConfig
	}
	m, e := decodeImage(raw)
	if e != nil {
		return e
	}
	if e = audit(m, h, cfg, limits); e != nil {
		return e
	}
	if len(m) != 0 {
		var meta metadata
		_ = decode(m[string(metaKey)], &meta)
		if meta.Format == 1 {
			return ErrMigrationRequired
		}
	}
	return install(tx, m)
}

// MigrateLegacySnapshot explicitly converts audited format-1 exclusive
// positions to format 2 in an EMPTY destination. The source is untouched. The
// host owns activation/swap, rollback and retention of the old snapshot.
func MigrateLegacySnapshot(tx kv.Writer, raw []byte, h HeaderReader, cfg Config, limits Limits) error {
	if tx == nil {
		return ErrConfig
	}
	old, e := decodeImage(raw)
	if e != nil {
		return e
	}
	if e = audit(old, h, cfg, limits); e != nil {
		return e
	}
	var meta metadata
	if decode(old[string(metaKey)], &meta) != nil || meta.Format != 1 {
		return ErrState
	}
	next := memoryImage{}
	e = old.ForEach([]byte("btc/evidence/v1/item/"), func(_, v []byte) error {
		var rec record
		if e := decode(v, &rec); e != nil {
			return e
		}
		c, e := verify(rec.Request, h, cfg, false)
		if e != nil {
			return e
		}
		// Internal reconstruction only, not a public re-verification grant.
		c.currentVerified = true
		_, e = StoreCandidate(next, c, limits)
		return e
	})
	if e != nil {
		return e
	}
	if e = audit(next, h, cfg, limits); e != nil {
		return e
	}
	return install(tx, next)
}
