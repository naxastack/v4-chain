// Package registry implements a bounded, deterministic test-address registry.
// It owns no secrets and performs no RPC, SDK, signing, scanning or issuance.
package registry

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

var (
	ErrDisabled     = errors.New("address registry disabled")
	ErrUnauthorized = errors.New("unauthorized address finalizer")
	ErrEvidence     = errors.New("address does not match approved request/evidence")
	ErrConflict     = errors.New("permanent address binding conflict")
	ErrNotReady     = errors.New("accepted Bitcoin checkpoint unavailable")
	ErrCapacity     = errors.New("address registry capacity or sequence exhausted")
	ErrState        = errors.New("invalid or missing address registry state")
)

const MaxSnapshotBytes = 1 << 20
const prefix = "btc/registry/v1/"

var metaKey = []byte(prefix + "meta")

type Point struct {
	Height uint32
	Hash   []byte
}
type Block struct {
	Height uint64
	Hash   []byte
}
type Entry struct {
	Recipient                                              string
	Script                                                 []byte
	CustodyKeyID, DerivationReference, GenerationReference string
	KeyEpoch                                               uint64
	RuleVersion                                            uint32
}
type Config struct {
	Enabled          bool
	ChainID, Network string
	Genesis          []byte
	ScanAnchor       Point
	Generators       []string
	MaxAddresses     uint32
	Entries          []Entry
	ControlScripts   [][]byte
}
type Registration struct {
	ID             uint64
	Checkpoint     Point
	HeaderRevision uint64
	RegisteredAt   Block
	Disputed       bool
}
type Record struct {
	RequestID    uint64
	Entry        Entry
	RequestedAt  Block
	Registration *Registration
}
type Result struct {
	Record  *Record
	Version uint64
	Created bool
}
type metadata struct {
	Config               Config
	NextRequest, Version uint64
	ConfigDigest         []byte
}
type image struct {
	Format               uint32
	Config               Config
	NextRequest, Version uint64
	Records              []Record
}
type getter interface{ Get([]byte) ([]byte, error) }

func text(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	for _, b := range []byte(s) {
		if b < 33 || b > 126 || b == '/' || b == '\\' {
			return false
		}
	}
	return true
}
func script(b []byte) bool { return len(b) == 22 && b[0] == 0 && b[1] == 20 }
func validPoint(p Point) bool {
	return len(p.Hash) == 32 && !bytes.Equal(p.Hash, make([]byte, 32)) && p.Height < math.MaxInt32
}
func validBlock(b Block) bool {
	return b.Height > 0 && len(b.Hash) == 32 && !bytes.Equal(b.Hash, make([]byte, 32))
}
func same(a, b any) bool { x, _ := json.Marshal(a); y, _ := json.Marshal(b); return bytes.Equal(x, y) }
func decode(b []byte, out any) error {
	if len(b) == 0 || len(b) > MaxSnapshotBytes {
		return ErrState
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		return e
	}
	if e := d.Decode(new(any)); e != io.EOF {
		return ErrState
	}
	return nil
}
func put(w kv.Writer, k []byte, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return w.Put(k, b)
}
func key(kind, owner string) []byte { return []byte(prefix + kind + "/" + owner) }
func requestKey(id uint64) []byte   { return key("request", fmt.Sprintf("%020d", id)) }
func scriptKey(kind string, b []byte) []byte {
	h := sha256.Sum256(b)
	return key(kind, hex.EncodeToString(h[:]))
}
func entryValid(e Entry) bool {
	return text(e.Recipient) && script(e.Script) && text(e.CustodyKeyID) && text(e.DerivationReference) && text(e.GenerationReference) && e.KeyEpoch > 0 && e.RuleVersion == 1
}

// Normalize checks and copies a complete approved public manifest. Production
// key ownership proofs and other Bitcoin networks are intentionally unsupported.
func Normalize(c Config) (Config, error) {
	b, e := json.Marshal(c)
	if e != nil || len(b) > MaxSnapshotBytes {
		return c, ErrEvidence
	}
	if e = json.Unmarshal(b, &c); e != nil {
		return c, e
	}
	g := chaincfg.RegressionNetParams.GenesisHash
	if c.Network != "regtest" || !bytes.Equal(c.Genesis, g[:]) || c.ScanAnchor.Height != 0 || !bytes.Equal(c.ScanAnchor.Hash, g[:]) || c.MaxAddresses < 1 || c.MaxAddresses > 100 || (!text(c.ChainID) && !(c.ChainID == "" && !c.Enabled)) || len(c.Generators) > 4 || len(c.Entries) > int(c.MaxAddresses) || len(c.ControlScripts) > 128 {
		return c, ErrEvidence
	}
	if c.Enabled && (len(c.Generators) == 0 || len(c.Entries) == 0) {
		return c, ErrEvidence
	}
	sort.Strings(c.Generators)
	for i, s := range c.Generators {
		if !text(s) || (i > 0 && s == c.Generators[i-1]) {
			return c, ErrEvidence
		}
	}
	controls := map[string]bool{}
	for _, s := range c.ControlScripts {
		if !script(s) || controls[string(s)] {
			return c, ErrEvidence
		}
		controls[string(s)] = true
	}
	sort.Slice(c.ControlScripts, func(i, j int) bool { return bytes.Compare(c.ControlScripts[i], c.ControlScripts[j]) < 0 })
	sort.Slice(c.Entries, func(i, j int) bool { return c.Entries[i].Recipient < c.Entries[j].Recipient })
	owners, scripts, paths, proofs := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, v := range c.Entries {
		if !entryValid(v) || !controls[string(v.Script)] || owners[v.Recipient] || scripts[string(v.Script)] || paths[v.DerivationReference] || proofs[v.GenerationReference] {
			return c, ErrEvidence
		}
		owners[v.Recipient] = true
		scripts[string(v.Script)] = true
		paths[v.DerivationReference] = true
		proofs[v.GenerationReference] = true
	}
	if len(c.Entries) == 0 {
		c.Entries = nil
	}
	if len(c.ControlScripts) == 0 {
		c.ControlScripts = nil
	}
	if len(c.Generators) == 0 {
		c.Generators = nil
	}
	return c, nil
}
func readMeta(g getter) (metadata, error) {
	var m metadata
	b, e := g.Get(metaKey)
	if e != nil {
		return m, e
	}
	if e = decode(b, &m); e != nil {
		return m, e
	}
	c := m.Config
	if len(m.ConfigDigest) != 32 {
		return m, ErrState
	}
	genesis := chaincfg.RegressionNetParams.GenesisHash
	if c.Network != "regtest" || !bytes.Equal(c.Genesis, genesis[:]) || c.ScanAnchor.Height != 0 || !bytes.Equal(c.ScanAnchor.Hash, genesis[:]) || (!text(c.ChainID) && !(c.ChainID == "" && !c.Enabled)) || c.MaxAddresses < 1 || c.MaxAddresses > 100 || len(c.Generators) > 4 || (c.Enabled && len(c.Generators) == 0) || len(c.Entries) != 0 || len(c.ControlScripts) != 0 || m.NextRequest > uint64(c.MaxAddresses) || m.Version > m.NextRequest {
		return m, ErrState
	}
	return m, nil
}
func readEntry(g getter, owner string) (Entry, error) {
	var v Entry
	b, e := g.Get(key("entry", owner))
	if e != nil {
		return v, e
	}
	if e = decode(b, &v); e != nil || !entryValid(v) || v.Recipient != owner {
		return v, ErrEvidence
	}
	return v, nil
}
func readRecord(g getter, owner string) (*Record, error) {
	b, e := g.Get(key("record", owner))
	if e != nil || b == nil {
		return nil, e
	}
	var r Record
	if e = decode(b, &r); e != nil {
		return nil, e
	}
	if r.Entry.Recipient != owner || r.RequestID == 0 || !validBlock(r.RequestedAt) {
		return nil, ErrState
	}
	entry, e := readEntry(g, owner)
	if e != nil || !same(entry, r.Entry) {
		return nil, ErrState
	}
	if r.Registration != nil {
		v := r.Registration
		if v.ID == 0 || !validPoint(v.Checkpoint) || !validBlock(v.RegisteredAt) || v.RegisteredAt.Height < r.RequestedAt.Height {
			return nil, ErrState
		}
	}
	return &r, nil
}
func readResult(g getter, owner string) (Result, error) {
	m, e := readMeta(g)
	if e != nil {
		return Result{}, e
	}
	r, e := readRecord(g, owner)
	if e != nil {
		return Result{}, e
	}
	if r != nil && (r.RequestID > m.NextRequest || (r.Registration != nil && r.Registration.ID > m.Version)) {
		return Result{}, ErrState
	}
	return Result{Record: r, Version: m.Version}, nil
}
func Get(s kv.Store, owner string) (out Result, err error) {
	if !text(owner) {
		return out, ErrEvidence
	}
	err = s.View(func(r kv.Reader) error { var e error; out, e = readResult(r, owner); return e })
	return
}

// Settings reads only authenticated metadata; full manifest auditing is in Export.
func Settings(s kv.Store) (Config, error) {
	var config Config
	e := s.View(func(r kv.Reader) error { m, e := readMeta(r); config = m.Config; return e })
	return config, e
}
func Lookup(s kv.Store, raw []byte) (out Result, err error) {
	if !script(raw) {
		return out, ErrEvidence
	}
	err = s.View(func(r kv.Reader) error {
		m, e := readMeta(r)
		if e != nil {
			return e
		}
		out.Version = m.Version
		b, e := r.Get(scriptKey("owner", raw))
		if e != nil || b == nil {
			return e
		}
		out, e = readResult(r, string(b))
		if e == nil && (out.Record == nil || out.Record.Registration == nil || !bytes.Equal(out.Record.Entry.Script, raw)) {
			return ErrState
		}
		return e
	})
	return
}
func Request(s kv.Store, chain, owner string, block Block) (out Result, err error) {
	if !text(owner) || !validBlock(block) {
		return out, ErrEvidence
	}
	err = s.Update(func(w kv.Writer) error {
		m, e := readMeta(w)
		if e != nil {
			return e
		}
		if !m.Config.Enabled {
			return ErrDisabled
		}
		if chain != m.Config.ChainID {
			return ErrEvidence
		}
		out, e = readResult(w, owner)
		if e != nil || out.Record != nil {
			return e
		}
		entry, e := readEntry(w, owner)
		if e != nil {
			return e
		}
		if m.NextRequest >= uint64(m.Config.MaxAddresses) || m.NextRequest == math.MaxUint64 {
			return ErrCapacity
		}
		m.NextRequest++
		r := Record{RequestID: m.NextRequest, Entry: entry, RequestedAt: block}
		if e = put(w, key("record", owner), r); e != nil {
			return e
		}
		if e = w.Put(requestKey(r.RequestID), []byte(owner)); e != nil {
			return e
		}
		if e = put(w, metaKey, m); e != nil {
			return e
		}
		out = Result{Record: &r, Version: m.Version, Created: true}
		return nil
	})
	return
}

// Finalize receives a host-validated tip, never an untrusted RPC/message tip.
// Already registered identical requests are inert even if that host is paused.
func Finalize(s kv.Store, chain, signer string, id uint64, entry Entry, block Block, head *Point, revision uint64, ready bool) (out Result, err error) {
	if !validBlock(block) || id == 0 || !entryValid(entry) {
		return out, ErrEvidence
	}
	err = s.Update(func(w kv.Writer) error {
		m, e := readMeta(w)
		if e != nil {
			return e
		}
		if !m.Config.Enabled {
			return ErrDisabled
		}
		if chain != m.Config.ChainID {
			return ErrEvidence
		}
		allowed := false
		for _, a := range m.Config.Generators {
			allowed = allowed || signer == a
		}
		if !allowed {
			return ErrUnauthorized
		}
		b, e := w.Get(requestKey(id))
		if e != nil {
			return e
		}
		if b == nil || string(b) != entry.Recipient {
			return ErrEvidence
		}
		out, e = readResult(w, string(b))
		if e != nil {
			return e
		}
		if out.Record == nil || out.Record.RequestID != id {
			return ErrState
		}
		if !same(out.Record.Entry, entry) {
			if out.Record.Registration != nil {
				return ErrConflict
			}
			return ErrEvidence
		}
		if out.Record.Registration != nil {
			return nil
		}
		if !ready || head == nil || !validPoint(*head) {
			return ErrNotReady
		}
		if m.Version == math.MaxUint64 {
			return ErrCapacity
		}
		existing, e := w.Get(scriptKey("owner", entry.Script))
		if e != nil {
			return e
		}
		if existing != nil {
			return ErrConflict
		}
		m.Version++
		out.Record.Registration = &Registration{ID: m.Version, Checkpoint: *head, HeaderRevision: revision, RegisteredAt: block}
		if e = put(w, key("record", entry.Recipient), out.Record); e != nil {
			return e
		}
		if e = w.Put(scriptKey("owner", entry.Script), []byte(entry.Recipient)); e != nil {
			return e
		}
		if e = put(w, metaKey, m); e != nil {
			return e
		}
		out.Version = m.Version
		out.Created = true
		return nil
	})
	return
}

// Records is a bounded host audit hook, not a public pagination/snapshot API.
func Records(s kv.Store) (out []Record, err error) {
	err = s.View(func(r kv.Reader) error {
		m, e := readMeta(r)
		if e != nil {
			return e
		}
		return r.ForEach([]byte(prefix+"record/"), func(k, b []byte) error {
			if len(out) >= int(m.Config.MaxAddresses) {
				return ErrState
			}
			owner := strings.TrimPrefix(string(k), prefix+"record/")
			v, e := readRecord(r, owner)
			if e != nil || v == nil {
				return ErrState
			}
			out = append(out, *v)
			return nil
		})
	})
	sort.Slice(out, func(i, j int) bool { return out[i].RequestID < out[j].RequestID })
	return
}

// Reconcile is called in the same host transaction as header selection. Once
// disputed, a binding cannot be cleared by a later fork or ordinary retry.
func Reconcile(s kv.Store, canonical func(Point) (bool, error)) ([]Record, error) {
	records, e := Records(s)
	if e != nil {
		return nil, e
	}
	var changed []Record
	for _, v := range records {
		if v.Registration == nil || v.Registration.Disputed {
			continue
		}
		ok, e := canonical(v.Registration.Checkpoint)
		if e != nil {
			return nil, e
		}
		if !ok {
			v.Registration.Disputed = true
			changed = append(changed, v)
		}
	}
	if len(changed) == 0 {
		return nil, nil
	}
	e = s.Update(func(w kv.Writer) error {
		for _, v := range changed {
			old, e := readRecord(w, v.Entry.Recipient)
			if e != nil || old == nil || old.RequestID != v.RequestID || old.Registration == nil || old.Registration.ID != v.Registration.ID {
				return ErrState
			}
			old.Registration.Disputed = true
			if e = put(w, key("record", v.Entry.Recipient), old); e != nil {
				return e
			}
		}
		return nil
	})
	return changed, e
}
func Export(s kv.Store) ([]byte, error) {
	var x image
	var digest []byte
	x.Format = 1
	e := s.View(func(r kv.Reader) error {
		m, e := readMeta(r)
		if e != nil {
			return e
		}
		x.Config = m.Config
		x.NextRequest = m.NextRequest
		x.Version = m.Version
		digest = m.ConfigDigest
		for _, kind := range []string{"entry", "control", "record"} {
			count := 0
			if e = r.ForEach([]byte(prefix+kind+"/"), func(k, b []byte) error {
				count++
				if count > 128 {
					return ErrState
				}
				switch kind {
				case "entry":
					var v Entry
					if e := decode(b, &v); e != nil {
						return e
					}
					if string(k) != string(key("entry", v.Recipient)) {
						return ErrState
					}
					x.Config.Entries = append(x.Config.Entries, v)
				case "control":
					if !script(b) || !bytes.Equal(k, scriptKey("control", b)) {
						return ErrState
					}
					x.Config.ControlScripts = append(x.Config.ControlScripts, b)
				case "record":
					v, e := readRecord(r, strings.TrimPrefix(string(k), prefix+"record/"))
					if e != nil {
						return e
					}
					x.Records = append(x.Records, *v)
				}
				return nil
			}); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil {
		return nil, e
	}
	if e = validateImage(&x); e != nil {
		return nil, e
	}
	b, _ := json.Marshal(x.Config)
	h := sha256.Sum256(b)
	if !bytes.Equal(h[:], digest) {
		return nil, ErrState
	}
	expected := map[string]bool{string(metaKey): true}
	for _, v := range x.Config.Entries {
		expected[string(key("entry", v.Recipient))] = true
	}
	for _, v := range x.Config.ControlScripts {
		expected[string(scriptKey("control", v))] = true
	}
	for _, v := range x.Records {
		expected[string(key("record", v.Entry.Recipient))] = true
		expected[string(requestKey(v.RequestID))] = true
		if v.Registration != nil {
			expected[string(scriptKey("owner", v.Entry.Script))] = true
		}
	}
	if e = s.View(func(r kv.Reader) error {
		n := 0
		e := r.ForEach([]byte(prefix), func(k, b []byte) error {
			n++
			if !expected[string(k)] {
				return ErrState
			}
			return nil
		})
		if e != nil {
			return e
		}
		if n != len(expected) {
			return ErrState
		}
		return nil
	}); e != nil {
		return nil, e
	}
	sort.Slice(x.Records, func(i, j int) bool { return x.Records[i].RequestID < x.Records[j].RequestID })
	for _, v := range x.Records {
		e = s.View(func(r kv.Reader) error {
			b, e := r.Get(requestKey(v.RequestID))
			if e != nil {
				return e
			}
			if string(b) != v.Entry.Recipient {
				return ErrState
			}
			if v.Registration != nil {
				b, e = r.Get(scriptKey("owner", v.Entry.Script))
				if e != nil {
					return e
				}
				if string(b) != v.Entry.Recipient {
					return ErrState
				}
			}
			return nil
		})
		if e != nil {
			return nil, e
		}
	}
	data, e := json.Marshal(x)
	if len(data) > MaxSnapshotBytes {
		return nil, ErrCapacity
	}
	return data, e
}
func validateImage(x *image) error {
	if x.Format != 1 || uint64(len(x.Records)) != x.NextRequest || x.NextRequest > uint64(x.Config.MaxAddresses) || x.Version > x.NextRequest {
		return ErrState
	}
	c, e := Normalize(x.Config)
	if e != nil {
		return e
	}
	x.Config = c
	entries := map[string]Entry{}
	for _, v := range c.Entries {
		entries[v.Recipient] = v
	}
	owners, ids, regs := map[string]bool{}, map[uint64]bool{}, map[uint64]bool{}
	for _, v := range x.Records {
		if !same(v.Entry, entries[v.Entry.Recipient]) || owners[v.Entry.Recipient] || v.RequestID == 0 || v.RequestID > x.NextRequest || ids[v.RequestID] || !validBlock(v.RequestedAt) {
			return ErrState
		}
		owners[v.Entry.Recipient] = true
		ids[v.RequestID] = true
		if r := v.Registration; r != nil {
			if r.ID == 0 || r.ID > x.Version || regs[r.ID] || !validPoint(r.Checkpoint) || !validBlock(r.RegisteredAt) || r.RegisteredAt.Height < v.RequestedAt.Height {
				return ErrState
			}
			regs[r.ID] = true
		}
	}
	if uint64(len(regs)) != x.Version {
		return ErrState
	}
	return nil
}

// Init imports only into an empty namespace. Snapshot provenance belongs to the
// trusted host; structural validation cannot authenticate historical block IDs.
func Init(s kv.Store, cfg Config, data []byte) error {
	c, e := Normalize(cfg)
	if e != nil {
		return e
	}
	x := image{Format: 1, Config: c}
	if len(data) > 0 {
		if e = decode(data, &x); e != nil {
			return e
		}
		if e = validateImage(&x); e != nil {
			return e
		}
		if !same(x.Config, c) {
			return ErrEvidence
		}
	}
	occupied := false
	if e = s.View(func(r kv.Reader) error {
		return r.ForEach([]byte(prefix), func([]byte, []byte) error { occupied = true; return nil })
	}); e != nil {
		return e
	}
	if occupied {
		return ErrConflict
	}
	return s.Update(func(w kv.Writer) error {
		if b, e := w.Get(metaKey); e != nil {
			return e
		} else if b != nil {
			return ErrConflict
		}
		for _, v := range c.Entries {
			if e = put(w, key("entry", v.Recipient), v); e != nil {
				return e
			}
		}
		for _, b := range c.ControlScripts {
			if e = w.Put(scriptKey("control", b), b); e != nil {
				return e
			}
		}
		for _, v := range x.Records {
			if e = put(w, key("record", v.Entry.Recipient), v); e != nil {
				return e
			}
			if e = w.Put(requestKey(v.RequestID), []byte(v.Entry.Recipient)); e != nil {
				return e
			}
			if v.Registration != nil {
				if e = w.Put(scriptKey("owner", v.Entry.Script), []byte(v.Entry.Recipient)); e != nil {
					return e
				}
			}
		}
		c.Entries = nil
		c.ControlScripts = nil
		full, _ := json.Marshal(x.Config)
		digest := sha256.Sum256(full)
		return put(w, metaKey, metadata{Config: c, NextRequest: x.NextRequest, Version: x.Version, ConfigDigest: digest[:]})
	})
}
