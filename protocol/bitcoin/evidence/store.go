package evidence

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"sort"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

// Limits are logical budgets, not filesystem quotas. The host owns the atomic
// transaction and MUST propagate any error; no partial callback may commit.
type Limits struct {
	MaxRecords, MaxBytes uint64
	MaxPositionRefs      uint32
}

func (l Limits) validate() error {
	if l.MaxRecords == 0 || l.MaxRecords > 4096 || l.MaxBytes == 0 || l.MaxBytes > 32<<20 || l.MaxPositionRefs == 0 || l.MaxPositionRefs > 8 {
		return ErrConfig
	}
	return nil
}

type StoreResult struct {
	Ref       Ref
	Duplicate bool
}
type record struct {
	Format  uint32
	Request Request
	Height  uint32
}
type metadata struct {
	Format         uint32
	Config         Config
	Limits         Limits
	Records, Bytes uint64
}

var metaKey = []byte("btc/evidence/v1/meta")
var bindingKey = []byte("btc/evidence/v1/bound")

// ErrMigrationRequired prevents an implicit rewrite of the legacy exclusive
// position index. Export and audit it, then use MigrateLegacySnapshot explicitly.
var ErrMigrationRequired = errors.New("legacy evidence requires explicit snapshot migration")

func decodePosition(raw []byte, format uint32, limit uint32) ([]chainhash.Hash, error) {
	if format == 1 {
		if len(raw) != 32 {
			return nil, ErrState
		}
		var id chainhash.Hash
		copy(id[:], raw)
		return []chainhash.Hash{id}, nil
	}
	var ids []chainhash.Hash
	if format != 2 || decode(raw, &ids) != nil || len(ids) == 0 || uint64(len(ids)) > uint64(limit) {
		return nil, ErrState
	}
	for i := 1; i < len(ids); i++ {
		if bytes.Compare(ids[i-1][:], ids[i][:]) >= 0 {
			return nil, ErrState
		}
	}
	return ids, nil
}

func hasPosition(ids []chainhash.Hash, id chainhash.Hash) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

func refKey(prefix string, ref Ref) []byte {
	k := append([]byte(prefix), ref.Genesis[:]...)
	k = append(k, ref.BlockHash[:]...)
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], ref.TxIndex)
	k = append(k, n[:]...)
	return k
}
func candidateKey(ref Ref) []byte {
	return append(refKey("btc/evidence/v1/item/", ref), ref.TxID[:]...)
}
func positionKey(ref Ref) []byte { return refKey("btc/evidence/v1/position/", ref) }
func outrefKey(ref Ref) []byte {
	k := append([]byte("btc/evidence/v1/outref/"), ref.Genesis[:]...)
	return append(k, ref.TxID[:]...)
}
func decode(raw []byte, v any) error {
	if len(raw) == 0 || len(raw) > 1<<20 {
		return ErrState
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return errors.Join(ErrState, e)
	}
	if e := d.Decode(new(any)); e != io.EOF {
		return ErrState
	}
	return nil
}
func toRecord(c Candidate) record {
	return record{1, Request{Genesis: c.cfg.Genesis, BlockHash: c.ref.BlockHash, RuleVersion: c.cfg.RuleVersion, TxIndex: c.ref.TxIndex, RawTx: c.raw, Siblings: c.siblings}, c.head.Height}
}

type fixedHeader struct{ head HeaderView }

func (h fixedHeader) Lookup(hash chainhash.Hash) (HeaderView, error) {
	if hash != h.head.Hash {
		return HeaderView{}, ErrState
	}
	return h.head, nil
}
func readRecord(raw []byte, h HeaderReader, cfg Config, ref Ref) (Candidate, error) {
	var rec record
	if e := decode(raw, &rec); e != nil {
		return Candidate{}, e
	}
	if rec.Format != 1 {
		return Candidate{}, ErrState
	}
	c, e := verify(rec.Request, h, cfg, false)
	if e != nil {
		return Candidate{}, errors.Join(ErrState, e)
	}
	if c.ref != ref || c.head.Height != rec.Height {
		return Candidate{}, ErrState
	}
	return c, nil
}

// LoadCandidate preserves orphan history for audit. It rechecks the proof
// against the authenticated historical header, but grants no current authority.
func LoadCandidate(r Getter, h HeaderReader, cfg Config, ref Ref) (Candidate, bool, error) {
	if e := cfg.Validate(); e != nil {
		return Candidate{}, false, e
	}
	if r == nil || h == nil || ref.Genesis != cfg.Genesis {
		return Candidate{}, false, ErrConfig
	}
	raw, e := r.Get(candidateKey(ref))
	if e != nil || raw == nil {
		return Candidate{}, false, e
	}
	mraw, e := r.Get(metaKey)
	if e != nil {
		return Candidate{}, false, e
	}
	bound, e := r.Get(bindingKey)
	if e != nil {
		return Candidate{}, false, e
	}
	var m metadata
	if e = decode(mraw, &m); e != nil {
		return Candidate{}, false, e
	}
	if (m.Format != 1 && m.Format != 2) || !bytes.Equal(bound, []byte{byte(m.Format)}) || m.Config != cfg || m.Limits.validate() != nil || m.Records == 0 || m.Records > m.Limits.MaxRecords || m.Bytes == 0 || m.Bytes > m.Limits.MaxBytes {
		return Candidate{}, false, ErrState
	}
	pos, e := r.Get(positionKey(ref))
	if e != nil {
		return Candidate{}, false, e
	}
	ids, e := decodePosition(pos, m.Format, m.Limits.MaxPositionRefs)
	if e != nil || !hasPosition(ids, ref.TxID) {
		return Candidate{}, false, ErrState
	}
	refsRaw, e := r.Get(outrefKey(ref))
	if e != nil {
		return Candidate{}, false, e
	}
	var refs []Ref
	if e = decode(refsRaw, &refs); e != nil {
		return Candidate{}, false, e
	}
	if len(refs) == 0 || uint64(len(refs)) > uint64(m.Limits.MaxPositionRefs) {
		return Candidate{}, false, ErrState
	}
	seen := map[Ref]bool{}
	for _, v := range refs {
		if v.Genesis != ref.Genesis || v.TxID != ref.TxID || seen[v] {
			return Candidate{}, false, ErrState
		}
		seen[v] = true
	}
	if !seen[ref] {
		return Candidate{}, false, ErrState
	}
	c, e := readRecord(raw, h, cfg, ref)
	return c, e == nil, e
}
func StoreCandidate(tx kv.Writer, c Candidate, limits Limits) (StoreResult, error) {
	result := StoreResult{Ref: c.ref}
	if tx == nil || !c.currentVerified {
		return result, ErrState
	}
	if e := c.cfg.Validate(); e != nil {
		return result, e
	}
	if e := limits.validate(); e != nil {
		return result, e
	}
	mraw, e := tx.Get(metaKey)
	if e != nil {
		return result, e
	}
	bound, e := tx.Get(bindingKey)
	if e != nil {
		return result, e
	}
	var m metadata
	if mraw == nil {
		if bound != nil {
			return result, ErrState
		}
		m = metadata{Format: 2, Config: c.cfg, Limits: limits}
	} else {
		if e = decode(mraw, &m); e != nil {
			return result, e
		}
		if (m.Format != 1 && m.Format != 2) || !bytes.Equal(bound, []byte{byte(m.Format)}) || m.Config != c.cfg || m.Limits != limits || m.Records == 0 || m.Records > limits.MaxRecords || m.Bytes == 0 || m.Bytes > limits.MaxBytes {
			return result, ErrState
		}
		if m.Format == 1 {
			return result, ErrMigrationRequired
		}
	}
	old, e := tx.Get(candidateKey(c.ref))
	if e != nil {
		return result, e
	}
	pos, e := tx.Get(positionKey(c.ref))
	if e != nil {
		return result, e
	}
	refsRaw, e := tx.Get(outrefKey(c.ref))
	if e != nil {
		return result, e
	}
	if mraw == nil && (old != nil || pos != nil || refsRaw != nil) {
		return result, ErrState
	}
	var ids []chainhash.Hash
	if pos != nil {
		ids, e = decodePosition(pos, m.Format, limits.MaxPositionRefs)
		if e != nil {
			return result, e
		}
	}
	var refs []Ref
	if refsRaw != nil {
		if e = decode(refsRaw, &refs); e != nil {
			return result, e
		}
		if len(refs) == 0 || uint64(len(refs)) > uint64(limits.MaxPositionRefs) {
			return result, ErrState
		}
	}
	seen := map[Ref]bool{}
	for _, r := range refs {
		if r.Genesis != c.ref.Genesis || r.TxID != c.ref.TxID || seen[r] {
			return result, ErrState
		}
		seen[r] = true
	}
	if old != nil {
		prior, e := readRecord(old, fixedHeader{c.head}, c.cfg, c.ref)
		if e != nil {
			return result, e
		}
		if !bytes.Equal(prior.nonWitness, c.nonWitness) {
			return result, ErrConflict
		}
		if !hasPosition(ids, c.ref.TxID) || !seen[c.ref] {
			return result, ErrState
		}
		result.Duplicate = true
		return result, nil
	}
	if seen[c.ref] {
		return result, ErrState
	}
	if hasPosition(ids, c.ref.TxID) {
		return result, ErrState
	}
	if m.Records >= limits.MaxRecords || uint64(len(refs)) >= uint64(limits.MaxPositionRefs) || uint64(len(ids)) >= uint64(limits.MaxPositionRefs) {
		return result, ErrBudget
	}
	rec, e := json.Marshal(toRecord(c))
	if e != nil {
		return result, e
	}
	refs = append(refs, c.ref)
	sort.Slice(refs, func(i, j int) bool { return bytes.Compare(candidateKey(refs[i]), candidateKey(refs[j])) < 0 })
	ids = append(ids, c.ref.TxID)
	sort.Slice(ids, func(i, j int) bool { return bytes.Compare(ids[i][:], ids[j][:]) < 0 })
	nextPosition, e := json.Marshal(ids)
	if e != nil {
		return result, e
	}
	nextRefs, e := json.Marshal(refs)
	if e != nil {
		return result, e
	}
	growth := uint64(len(candidateKey(c.ref)) + len(rec))
	if pos == nil {
		growth += uint64(len(positionKey(c.ref)) + len(nextPosition))
	} else {
		growth += uint64(len(nextPosition) - len(pos))
	}
	if refsRaw == nil {
		growth += uint64(len(outrefKey(c.ref)) + len(nextRefs))
	} else {
		growth += uint64(len(nextRefs) - len(refsRaw))
	}
	if growth > limits.MaxBytes || m.Bytes > limits.MaxBytes-growth {
		return result, ErrBudget
	}
	m.Bytes += growth
	m.Records++
	mb, e := json.Marshal(m)
	if e != nil {
		return result, e
	}
	// No mutation precedes complete validation/budget preflight. Backend failures
	// still require the owner to roll back the whole Store.Update/CacheContext.
	for _, v := range []struct{ k, b []byte }{{candidateKey(c.ref), rec}, {positionKey(c.ref), nextPosition}, {outrefKey(c.ref), nextRefs}, {bindingKey, []byte{2}}, {metaKey, mb}} {
		if e = tx.Put(v.k, v.b); e != nil {
			return result, e
		}
	}
	return result, nil
}
