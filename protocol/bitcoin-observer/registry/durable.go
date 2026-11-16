package registry

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"

	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

// BackfillJob is an initial address-fact task, not qualified coverage or credit.
// The captured target is inclusive. A worker must verify its selected ancestry.
type BackfillJob struct {
	RegistrationID  uint64
	RegistryVersion uint64
	Script          []byte
	Anchor          Point
	Target          Point
	NextHeight      uint32
	AnchorProcessed bool
	LastHash        []byte
	Status          string
}

// SavedSnapshot is an immutable installation record. Mutable worker progress
// belongs in separate records; it must never rewrite this installation evidence.
type SavedSnapshot struct {
	Format uint32
	Page   Page
	Jobs   []BackfillJob
}

var activeSnapshotKey = []byte("registry/v1/active")

// LoadAndInstall reuses Load's fixed-S pagination, synchronization and digest
// checks. A failed/cancelled query never changes the currently installed state.
// Network calls run before acquiring a storage transaction; the expected
// revision rejects any concurrent change rather than overwriting it.
func LoadAndInstall(ctx context.Context, source Source, db *store.Store, expected uint64, chain string) (uint64, error) {
	if source == nil || db == nil {
		return 0, store.ErrConfig
	}
	index, e := Load(ctx, source, chain)
	if e != nil {
		return 0, e
	}
	if e = ctx.Err(); e != nil {
		return 0, e
	}
	return InstallSnapshot(db, expected, chain, index.snapshot)
}

func snapshotRecord(chain string, p Page) (SavedSnapshot, error) {
	if p.V2 != nil {
		return SavedSnapshot{}, ErrSnapshot
	}
	if _, e := NewIndex(chain, p); e != nil {
		return SavedSnapshot{}, e
	}
	if p.Tip.Height < p.Anchor.Height || len(p.Tip.Hash) != 32 || (p.Tip.Height == p.Anchor.Height && !bytes.Equal(p.Tip.Hash, p.Anchor.Hash)) {
		return SavedSnapshot{}, ErrSnapshot
	}
	// Copy caller-owned slices before staging or returning installation records.
	b, e := json.Marshal(p)
	if e != nil {
		return SavedSnapshot{}, e
	}
	var owned Page
	if e = json.Unmarshal(b, &owned); e != nil {
		return SavedSnapshot{}, e
	}
	r := SavedSnapshot{Format: 1, Page: owned, Jobs: make([]BackfillJob, 0, len(owned.Addresses))}
	for _, a := range owned.Addresses {
		// Disputed owners remain indexed and scanned, but gain no credit authority.
		r.Jobs = append(r.Jobs, BackfillJob{RegistrationID: a.ID, RegistryVersion: owned.Snapshot.Version, Script: bytes.Clone(a.Script), Anchor: owned.Anchor, Target: owned.Tip, NextHeight: owned.Anchor.Height, Status: "Pending"})
	}
	return r, nil
}

func decodeSnapshot(chain string, b []byte) (SavedSnapshot, error) {
	var r SavedSnapshot
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(&r); e != nil {
		return r, ErrSnapshot
	}
	if e := d.Decode(new(any)); e != io.EOF {
		return r, ErrSnapshot
	}
	want, e := snapshotRecord(chain, r.Page)
	if e != nil || !same(r, want) {
		return r, ErrSnapshot
	}
	return r, nil
}

func installationKey(b []byte) []byte {
	h := sha256.Sum256(b)
	return []byte("registry/v1/installation/" + hex.EncodeToString(h[:]))
}

// ReadSnapshot audits the active immutable installation and its complete jobs.
// It does not authenticate a remote node, nor certify captured Bitcoin ancestry.
func ReadSnapshot(db *store.Store, chain string) (SavedSnapshot, error) {
	var result SavedSnapshot
	if db == nil {
		return result, store.ErrConfig
	}
	e := db.View(func(v store.View) error {
		var e error
		result, e = SnapshotFrom(v, chain)
		return e
	})
	return result, e
}

// SnapshotFrom audits the same fixed installation inside a caller's existing
// transaction. It avoids reentrant store.View in coordinated recovery.
func SnapshotFrom(r interface{ Get([]byte) ([]byte, error) }, chain string) (SavedSnapshot, error) {
	v2, e := r.Get(activeV2Key)
	if e != nil {
		return SavedSnapshot{}, e
	}
	if v2 != nil {
		s, e := readInstall(r, string(v2))
		if e != nil {
			return SavedSnapshot{}, e
		}
		if !s.Complete || !sameManifest(s.Current, s.Ref.State.Core()) || s.Ref.State.NaxaChainId != chain {
			return SavedSnapshot{}, ErrSnapshot
		}
		return SavedSnapshot{Format: 2, Page: PageFromV2(localRef(s.Ref))}, nil
	}

	var empty SavedSnapshot
	key, e := r.Get(activeSnapshotKey)
	if e != nil {
		return empty, e
	}
	if len(key) == 0 {
		return empty, ErrSnapshot
	}
	b, e := r.Get(key)
	if e != nil {
		return empty, e
	}
	if !bytes.Equal(key, installationKey(b)) {
		return empty, ErrSnapshot
	}
	return decodeSnapshot(chain, b)
}

// InstallSnapshot accepts only an already complete fixed-S page, obtained from
// the authenticated synchronized local node. It must not combine latest pages.
// It commits the immutable index/job bundle and active pointer together. Old
// installations survive version changes; no worker watermark is transferred.
// Expected revision serializes installation with all other store consumers.
func InstallSnapshot(db *store.Store, expected uint64, chain string, p Page) (uint64, error) {
	if db == nil {
		return 0, store.ErrConfig
	}
	next, e := snapshotRecord(chain, p)
	if e != nil {
		return 0, e
	}
	body, e := json.Marshal(next)
	if e != nil {
		return 0, e
	}
	key := installationKey(body)
	identical := false
	// A sentinel rolls back a read-only retry, so retries do not burn revisions.
	retry := &snapshotRetry{}
	rev, e := db.Update(expected, func(tx *store.Tx) error {
		if v2, e := tx.Get(activeV2Key); e != nil {
			return e
		} else if v2 != nil {
			return ErrSnapshot
		}
		active, e := tx.Get(activeSnapshotKey)
		if e != nil {
			return e
		}
		if len(active) > 0 {
			oldBody, e := tx.Get(active)
			if e != nil {
				return e
			}
			if !bytes.Equal(active, installationKey(oldBody)) {
				return ErrSnapshot
			}
			old, e := decodeSnapshot(chain, oldBody)
			if e != nil {
				return e
			}
			if bytes.Equal(active, key) {
				identical = true
				return retry
			}
			a, b := old.Page, next.Page
			if a.Snapshot.ChainID != b.Snapshot.ChainID || a.Snapshot.Network != b.Snapshot.Network || !bytes.Equal(a.Snapshot.Genesis, b.Snapshot.Genesis) || b.Snapshot.Height <= a.Snapshot.Height || b.Snapshot.Version < a.Snapshot.Version || !same(a.Anchor, b.Anchor) || !same(a.Controls, b.Controls) || len(b.Addresses) < len(a.Addresses) {
				return ErrSnapshot
			}
			for n, owner := range a.Addresses {
				newOwner := b.Addresses[n]
				if owner.ID != newOwner.ID || owner.Recipient != newOwner.Recipient || !bytes.Equal(owner.Script, newOwner.Script) || !same(owner.ScanStartBlock, newOwner.ScanStartBlock) {
					return ErrSnapshot
				}
			}
		}
		prior, e := tx.Get(key)
		if e != nil {
			return e
		}
		if prior != nil && !bytes.Equal(prior, body) {
			return ErrSnapshot
		}
		if e = tx.Put(key, body); e != nil {
			return e
		}
		return tx.Put(activeSnapshotKey, key)
	})
	if identical && e == retry {
		return expected, nil
	}
	return rev, e
}

type snapshotRetry struct{}

func (*snapshotRetry) Error() string { return "snapshot already installed" }
