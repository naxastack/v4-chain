package registry

import (
	"bytes"
	"encoding/binary"
	"encoding/json"

	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
)

var legacyBaseKey = []byte("registry/v2/legacy-base")

type LegacyWork struct {
	Snapshot SavedSnapshot
	Target   Point
}

type LegacyBase struct {
	Pending                   *LegacyWork
	PendingComplete           bool
	Format                    uint32
	Chain                     string
	SourceStamp, SourceDomain [32]byte
	SourceRevision            uint64
	Snapshot                  SavedSnapshot
	Verified, WorkComplete    bool
}

func LegacyBaseAuxKeys() []string { return []string{string(legacyBaseKey), string(registryUsageKey)} }
func LegacyBaseFrom(r interface{ Get([]byte) ([]byte, error) }, chain string) (*LegacyBase, error) {
	raw, e := r.Get(legacyBaseKey)
	if e != nil || raw == nil {
		return nil, e
	}
	var b LegacyBase
	if e = decodeV2(raw, &b); e != nil {
		return nil, e
	}
	if b.Format != 2 || b.Chain != chain || b.SourceStamp == ([32]byte{}) || b.SourceDomain == ([32]byte{}) || b.Snapshot.Format != 1 {
		return nil, ErrSnapshot
	}
	rebuilt, e := snapshotRecord(chain, b.Snapshot.Page)
	if e != nil || !same(rebuilt, b.Snapshot) {
		return nil, ErrSnapshot
	}
	if b.Pending != nil {
		p := b.Pending
		rebuilt, e := snapshotRecord(chain, p.Snapshot.Page)
		if e != nil || p.Snapshot.Format != 1 || !same(rebuilt, p.Snapshot) || p.Snapshot.Page.Snapshot.Version >= b.Snapshot.Page.Snapshot.Version || !bytes.Equal(p.Snapshot.Page.Snapshot.ControlDigest, b.Snapshot.Page.Snapshot.ControlDigest) || p.Target.Height > 4096 || len(p.Target.Hash) != 32 {
			return nil, ErrSnapshot
		}
	}
	return &b, nil
}

// StageLegacyBase retains genuine v1 provenance. It does not manufacture a TSS
// reference; the first complete public v2 installation must prove inclusion.
func StageLegacyBase(tx *store.Tx, chain string, sourceStamp, sourceDomain [32]byte, sourceRevision uint64, pending ...LegacyWork) error {
	if len(pending) > 1 {
		return ErrSnapshot
	}
	if tx == nil || sourceStamp == ([32]byte{}) || sourceDomain == ([32]byte{}) {
		return ErrSnapshot
	}
	old, e := tx.Get(legacyBaseKey)
	if e != nil {
		return e
	}
	if old != nil {
		return ErrSnapshot
	}
	snapshot, e := SnapshotFrom(tx, chain)
	if e != nil {
		return e
	}
	if snapshot.Format != 1 {
		return ErrSnapshot
	}
	usage, e := readUsage(tx)
	if e != nil {
		return e
	}
	bounded := &registryTx{tx: tx, usage: usage}
	b := LegacyBase{Format: 2, Chain: chain, SourceStamp: sourceStamp, SourceDomain: sourceDomain, SourceRevision: sourceRevision, Snapshot: snapshot}
	if len(pending) == 1 {
		p := pending[0]
		b.Pending = &p
	}
	if e = putV2(bounded, legacyBaseKey, b); e != nil {
		return e
	}
	return saveRegistryUsage(tx, bounded.usage)
}
func saveRegistryUsage(tx *store.Tx, u registryUsage) error {
	raw, e := json.Marshal(u)
	if e != nil {
		return e
	}
	if len(raw)+len(registryUsageKey) > registryCounterReserve {
		return store.ErrBudget
	}
	return tx.Put(registryUsageKey, raw)
}
func verifyLegacyBase(tx *registryTx, s installationV2) error {
	base, e := LegacyBaseFrom(tx, s.Ref.State.NaxaChainId)
	if e != nil || base == nil {
		return e
	}
	page := base.Snapshot.Page
	if s.Current.LegacyControls != uint64(len(page.Controls)) || s.Current.LegacyRegistrations < uint64(len(page.Addresses)) {
		return ErrSnapshot
	}
	for _, script := range page.Controls {
		raw, e := tx.Get(versionKey(s.Lineage, "control", script, 0))
		if e != nil {
			return e
		}
		if len(raw) != 8 {
			return ErrSnapshot
		}
		rev := binary.BigEndian.Uint64(raw)
		if rev == 0 || rev > s.Current.Revision {
			return ErrSnapshot
		}
		body, e := tx.Get(versionKey(s.Lineage, "revision", nil, rev))
		if e != nil {
			return e
		}
		var event core.PublicRevision
		if e = decodeV2(body, &event); e != nil {
			return e
		}
		if event.Kind != core.ControlAdded || event.ProvenanceKind != 2 || !bytes.Equal(event.Script, script) {
			return ErrSnapshot
		}
	}
	for _, old := range page.Addresses {
		raw, e := tx.Get(versionKey(s.Lineage, "latest", old.Script, 0))
		if e != nil {
			return e
		}
		if len(raw) != 8 {
			return ErrSnapshot
		}
		rev := binary.BigEndian.Uint64(raw)
		if rev == 0 || rev > s.Current.Revision {
			return ErrSnapshot
		}
		body, e := tx.Get(versionKey(s.Lineage, "address", old.Script, rev))
		if e != nil {
			return e
		}
		var a Address
		if e = decodeV2(body, &a); e != nil {
			return e
		}
		if a.ID != old.ID || a.LegacyRecipient != old.Recipient || !bytes.Equal(a.Script, old.Script) || !same(a.ScanStartBlock, old.ScanStartBlock) {
			return ErrSnapshot
		}
	}
	base.Verified = true
	return putV2(tx, legacyBaseKey, base)
}
func StageLegacyWorkComplete(tx *store.Tx, chain string) error {
	base, e := LegacyBaseFrom(tx, chain)
	if e != nil {
		return e
	}
	if base == nil || !base.Verified {
		return ErrSnapshot
	}
	if base.WorkComplete {
		return nil
	}
	usage, e := readUsage(tx)
	if e != nil {
		return e
	}
	bounded := &registryTx{tx: tx, usage: usage}
	base.WorkComplete = true
	if e = putV2(bounded, legacyBaseKey, base); e != nil {
		return e
	}
	return saveRegistryUsage(tx, bounded.usage)
}

func StageLegacyPendingComplete(tx *store.Tx, chain string) error {
	base, e := LegacyBaseFrom(tx, chain)
	if e != nil {
		return e
	}
	if base == nil || !base.Verified || base.Pending == nil {
		return ErrSnapshot
	}
	usage, e := readUsage(tx)
	if e != nil {
		return e
	}
	bounded := &registryTx{tx: tx, usage: usage}
	base.PendingComplete = true
	if e = putV2(bounded, legacyBaseKey, base); e != nil {
		return e
	}
	return saveRegistryUsage(tx, bounded.usage)
}

// FindLegacySnapshot resolves an older active proof stream to genuine retained
// v1 metadata. It never invents an old reference from current v2 fields.
func FindLegacySnapshot(db *store.Store, chain string, version uint64, controls []byte) (SavedSnapshot, error) {
	var found SavedSnapshot
	e := db.View(func(v store.View) error {
		return v.ForEach([]byte("registry/v1/installation/"), func(k, b []byte) error {
			if !bytes.Equal(k, installationKey(b)) {
				return ErrSnapshot
			}
			snapshot, e := decodeSnapshot(chain, b)
			if e != nil {
				return e
			}
			if found.Format == 0 && snapshot.Page.Snapshot.Version == version && bytes.Equal(snapshot.Page.Snapshot.ControlDigest, controls) {
				found = snapshot
			}
			return nil
		})
	})
	if e != nil {
		return found, e
	}
	if found.Format == 0 {
		return found, ErrSnapshot
	}
	return found, nil
}
