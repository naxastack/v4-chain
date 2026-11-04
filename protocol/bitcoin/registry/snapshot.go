package registry

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"sort"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

var ErrSnapshot = errors.New("SnapshotUnavailable: invalid or mismatched registry snapshot/page")
var ErrGap = errors.New("RegistryGap: unavailable registration interval")

// Snapshot is an owned, audited, bounded read image. Callers must not mutate it.
// Digest includes requests and safety flags; Version counts registrations only.
type Snapshot struct {
	Config  Config
	Version uint64
	Records []Record
	Digest  []byte
}
type Page struct {
	Records []Record
	Next    []byte
	Total   uint64
}

// frozenStore implements a read-only KV snapshot, not a second persistence engine.
type frozenStore map[string][]byte

func (s frozenStore) Get(k []byte) ([]byte, error) { return bytes.Clone(s[string(k)]), nil }
func (s frozenStore) ForEach(p []byte, f func([]byte, []byte) error) error {
	keys := make([]string, 0, len(s))
	for k := range s {
		if bytes.HasPrefix([]byte(k), p) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		if e := f([]byte(k), bytes.Clone(s[k])); e != nil {
			return e
		}
	}
	return nil
}
func (s frozenStore) View(f func(kv.Reader) error) error { return f(s) }
func (s frozenStore) Update(func(kv.Writer) error) error { return ErrState }

// Capture freezes exactly one Store.View before using the existing full audit.
// No writes, caches across calls or caller-provided historical state are used.
func Capture(s kv.Store) (out Snapshot, err error) {
	frozen := frozenStore{}
	size := 0
	err = s.View(func(r kv.Reader) error {
		return r.ForEach([]byte(prefix), func(k, v []byte) error {
			size += len(k) + len(v)
			if size > MaxSnapshotBytes || len(frozen) >= 600 {
				return ErrCapacity
			}
			frozen[string(k)] = bytes.Clone(v)
			return nil
		})
	})
	if err != nil {
		return
	}
	data, e := Export(frozen)
	if e != nil {
		return out, e
	}
	var x image
	if e = json.Unmarshal(data, &x); e != nil {
		return out, e
	}
	if !x.Config.Enabled {
		return out, ErrDisabled
	}
	digest := sha256.Sum256(data)
	out = Snapshot{Config: x.Config, Version: x.Version, Digest: digest[:]}
	for _, r := range x.Records {
		if r.Registration != nil {
			out.Records = append(out.Records, r)
		}
	}
	sort.Slice(out.Records, func(i, j int) bool { return out.Records[i].Registration.ID < out.Records[j].Registration.ID })
	for i, r := range out.Records {
		if r.Registration.ID != uint64(i+1) {
			return Snapshot{}, ErrGap
		}
	}
	// The public view contains no pending user-to-script mappings.
	out.Config.Entries = nil
	return out, nil
}

type pageCursor struct {
	Format                 uint32
	Purpose                string
	Domain, Digest         []byte
	After, To, Limit, Next uint64
	Checksum               []byte
}

func cursorSum(c pageCursor) []byte {
	c.Checksum = nil
	b, _ := json.Marshal(c)
	h := sha256.Sum256(b)
	return h[:]
}

// Page binds a public cursor to the host's exact committed snapshot identity.
// Checksums detect corruption, not malicious clients or untrusted RPC providers.
func (s Snapshot) Page(purpose string, domain []byte, after, to, limit uint64, key []byte) (out Page, err error) {
	if len(key) > 1024 || len(domain) > 4096 || len(s.Digest) != 32 || (purpose != "snapshot" && purpose != "changes") {
		return out, ErrSnapshot
	}
	if after > to || to != s.Version {
		return out, ErrGap
	}
	if purpose == "snapshot" && after != 0 {
		return out, ErrSnapshot
	}
	if limit == 0 {
		limit = 25
	}
	if limit > 50 {
		return out, ErrSnapshot
	}
	c := pageCursor{Format: 1, Purpose: purpose, Domain: domain, Digest: s.Digest, After: after, To: to, Limit: limit}
	if len(key) > 0 {
		var old pageCursor
		if e := decode(key, &old); e != nil {
			return out, ErrSnapshot
		}
		if !bytes.Equal(old.Checksum, cursorSum(old)) || old.Next == 0 || old.Next >= to-after {
			return out, ErrSnapshot
		}
		c.Next = old.Next
		c.Checksum = old.Checksum
		if !same(c, old) {
			return out, ErrSnapshot
		}
	}
	if uint64(len(s.Records)) != s.Version {
		return out, ErrGap
	}
	for i, r := range s.Records {
		if r.Registration == nil || r.Registration.ID != uint64(i+1) {
			return out, ErrGap
		}
	}
	out.Total = to - after
	end := c.Next + limit
	if end > out.Total {
		end = out.Total
	}
	for _, r := range s.Records[after+c.Next : after+end] {
		b, _ := json.Marshal(r)
		var owned Record
		_ = json.Unmarshal(b, &owned)
		out.Records = append(out.Records, owned)
	}
	if end < out.Total {
		c.Next = end
		c.Checksum = cursorSum(c)
		out.Next, _ = json.Marshal(c)
	}
	return out, nil
}
func (s Snapshot) Lookup(raw []byte) (Result, error) {
	if !script(raw) {
		return Result{}, ErrEvidence
	}
	for _, r := range s.Records {
		if bytes.Equal(raw, r.Entry.Script) {
			b, _ := json.Marshal(r)
			var copy Record
			_ = json.Unmarshal(b, &copy)
			return Result{Record: &copy, Version: s.Version}, nil
		}
	}
	return Result{Version: s.Version}, nil
}
