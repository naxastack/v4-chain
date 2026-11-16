package noderuntime

import (
	"bytes"
	"context"
	"errors"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/backfill"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/certification"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/headerfeed"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/reorg"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
)

func (d *driver) setRegistryV2(source registry.SourceV2, encode func([]byte) (string, error)) error {
	return d.setRegistryV2WithLimits(source, encode, registry.DefaultRegistryLimits())
}
func (d *driver) setRegistryV2WithLimits(source registry.SourceV2, encode func([]byte) (string, error), limits registry.RegistryLimits) error {
	if source == nil {
		return store.ErrConfig
	}
	index, e := registry.NewRegistryDBWithLimits(d.db, encode, limits)
	if e != nil {
		return e
	}
	d.v2 = index
	d.v2Source = source
	return nil
}
func (d *driver) closeRegistry() error {
	if d.v2Cache != nil {
		e := d.v2Cache.Close()
		d.v2Cache = nil
		d.v2CacheID = ""
		return e
	}
	return nil
}
func (d *driver) registryReader(ctx context.Context, id string) (registry.RegistryScriptReader, error) {
	if d.v2Cache != nil && d.v2CacheID == id {
		fresh, e := d.v2.ViewRef(ctx, id)
		if e != nil {
			return nil, e
		}
		if e = d.v2Cache.RefreshLocator(fresh); e != nil {
			return nil, e
		}
		return d.v2Cache, nil
	}
	if e := d.closeRegistry(); e != nil {
		return nil, e
	}
	pin, e := d.v2.Open(ctx, id)
	if e != nil {
		return nil, e
	}
	cached, e := registry.NewCachedReader(pin, 64, 1<<20)
	if e != nil {
		pin.Close()
		return nil, e
	}
	d.v2Cache = cached
	d.v2CacheID = id
	return cached, nil
}
func (d *driver) installRegistry(ctx context.Context, latest rw.RegistrySnapshotRefV2) error {
	pending, e := d.v2.PendingInstallations(ctx)
	if e != nil {
		return e
	}
	var target registry.PendingInstallation
	if len(pending) > 0 {
		target = pending[0]
	} else {
		var base *registry.PinnedReader
		_, present, e := d.v2.ActiveID(ctx)
		if e != nil {
			return e
		}
		if present {
			base, e = d.v2.OpenActive(ctx)
			if e != nil {
				return e
			}
			defer base.Close()
		}
		// An authenticated root may change only before any control/allocation.
		// Rebuild an empty lineage instead of appending a different root to it.
		if base != nil {
			m := base.Ref().Manifest
			if m.ControlCount == 0 && m.RegistrationCount == 0 && m.LegacyIDReserve == 0 && !bytes.Equal(m.RootBindingDigest, latest.State.RootBindingDigest) {
				base = nil
			}
		}
		id, e := d.v2.BeginInstall(ctx, latest, base)
		if e != nil {
			return e
		}
		target = registry.PendingInstallation{ID: id, Snapshot: latest}
	}
	_, e = d.v2.InstallStep(ctx, d.v2Source, target.ID, target.Snapshot)
	return e
}
func (d *driver) indexProgress(ctx context.Context, result tickResult) (tickResult, error) {
	next, e := d.history.Next()
	if e != nil {
		return result, e
	}
	result.Next = next
	if next > 0 {
		hash, e := d.history.Hash(ctx, int64(next)-1)
		if e != nil {
			return result, e
		}
		result.IndexedHash = hash.String()
	}
	return result, nil
}

// stepV2 serializes bounded installation, history, FIFO scanning and evidence
// assembly. Slot pressure drains old jobs; logical/disk errors remain errors.
func (d *driver) stepV2(ctx context.Context, latest rw.RegistrySnapshotRefV2, tip registry.Point) (tickResult, error) {
	result := tickResult{Phase: "installing_registry"}
	if d.v2 == nil {
		return result, store.ErrConfig
	}
	if e := rw.ValidateSnapshot(latest); e != nil {
		return result, e
	}
	if latest.State.Paused {
		return result, registry.ErrSnapshot
	}
	if latest.State.NaxaChainId != d.chain {
		return result, store.ErrConfig
	}
	if e := d.db.View(func(v store.View) error { return safety.Check(v) }); e != nil {
		return result, e
	}
	if e := d.installRegistry(ctx, latest); e != nil && !errors.Is(e, registry.ErrWorkLimit) {
		return result, errors.Join(errRegistryInstallStep, e)
	}
	active, present, e := d.v2.ActiveID(ctx)
	if e != nil || !present {
		return result, e
	}
	accepted := registry.Point{Height: latest.AcceptedTip.Height, Hash: latest.AcceptedTip.Hash}
	recovery := reorg.Coordinator{DB: d.db, Source: d.source, Chain: d.chain, Account: d.account, MaxDepth: history.MaxBlocks, AcceptedTip: &accepted}
	if _, e = recovery.Recover(ctx, tip); e != nil {
		if !errors.Is(e, reorg.ErrNotAligned) {
			return result, e
		}
		feed := headerfeed.Worker{DB: d.db, Source: d.source, Account: d.account}
		publication, err := feed.Step(ctx, tip)
		if err != nil {
			return result, err
		}
		result.HeaderPublicationNext = publication.Next
		result.Phase = "waiting_accepted_fork"
		return d.indexProgress(ctx, result)
	}
	next, e := d.history.Next()
	if e != nil {
		return result, e
	}
	if next <= tip.Height {
		_, e = d.history.ExtendStaged(ctx, d.source, func(tx *store.Tx, height uint32, hash chainhash.Hash, header []byte) error {
			item, e := outbox.HeaderItem(*chaincfg.RegressionNetParams.GenesisHash, int64(height), hash, header)
			if e != nil {
				return e
			}
			_, e = outbox.Stage(tx, d.account, []outbox.Item{item})
			return e
		})
		if e != nil {
			return result, e
		}
		next++
	}
	result, e = d.indexProgress(ctx, result)
	if e != nil {
		return result, e
	}
	if next <= accepted.Height {
		result.Phase = "waiting_history"
		return result, nil
	}
	if used, legacyResult, err := d.legacyWork(ctx, accepted, result); used || err != nil {
		return legacyResult, err
	}
	queued, e := d.v2.PendingViews(ctx)
	if e != nil {
		return result, e
	}
	workID := active
	targetHeight := accepted.Height
	if len(queued) > 0 {
		workID = queued[0].ID
		targetHeight = queued[0].Ref.Tip.Height
		if targetHeight > accepted.Height {
			result.Phase = "waiting_accepted_target"
			return result, nil
		}
	}
	reader, e := d.registryReader(ctx, workID)
	if e != nil {
		return result, e
	}
	targetHash, e := d.history.Hash(ctx, int64(targetHeight))
	if e != nil {
		return result, e
	}
	target := registry.Point{Height: targetHeight, Hash: targetHash[:]}
	if start := reader.Ref().WorkStart; start != nil {
		effective, err := reorg.ResolveScanStart(ctx, d.db, d.source, *start, target, 128)
		if errors.Is(err, reorg.ErrScanStartWaiting) {
			result.Phase = "waiting_scan_start"
			return result, nil
		}
		if err != nil {
			return result, err
		}
		ref := reader.Ref()
		ref.WorkStart = &effective
		reader = scanStartReader{RegistryScriptReader: reader, ref: ref}
	}
	worker := backfill.Worker{DB: d.db, History: d.history, Chain: d.chain, RegistryReader: reader, Target: &target}
	scanned, e := worker.Step(ctx)
	if e != nil {
		return result, e
	}
	result.Covered = scanned.Done
	result.Phase = "backfilling"
	if !scanned.Done {
		return result, nil
	}
	assembly := certification.V2Worker{DB: d.db, History: d.history, Reader: reader, Chain: d.chain, Account: d.account, Target: &target}
	assembled, e := assembly.Step(ctx)
	if e != nil {
		return result, e
	}
	result.Assembled = assembled.Done
	result.Phase = "assembling"
	if assembled.Done {
		if len(queued) > 0 {
			if e = d.v2.CompleteWork(ctx, workID); e != nil {
				return result, e
			}
		}
		result.Phase = "waiting_transport"
	}
	return result, nil
}

func (d *driver) legacyWork(ctx context.Context, accepted registry.Point, result tickResult) (bool, tickResult, error) {
	var base *registry.LegacyBase
	e := d.db.View(func(v store.View) error { var e error; base, e = registry.LegacyBaseFrom(v, d.chain); return e })
	if e != nil {
		return true, result, e
	}
	if base == nil || base.WorkComplete {
		return false, result, nil
	}
	if !base.Verified {
		return true, result, registry.ErrSnapshot
	}
	page := base.Snapshot.Page
	pending := base.Pending != nil && !base.PendingComplete
	workTarget := page.Tip
	if pending {
		page = base.Pending.Snapshot.Page
		workTarget = base.Pending.Target
	}
	if workTarget.Height > accepted.Height {
		result.Phase = "waiting_legacy_target"
		return true, result, nil
	}
	hash, e := d.history.Hash(ctx, int64(workTarget.Height))
	if e != nil {
		return true, result, e
	}
	target := registry.Point{Height: workTarget.Height, Hash: hash[:]}
	back := backfill.Worker{DB: d.db, History: d.history, Chain: d.chain, LegacyPage: &page, Target: &target}
	scanned, e := back.Step(ctx)
	if e != nil {
		return true, result, e
	}
	result.Covered = scanned.Done
	result.Phase = "legacy_backfilling"
	if !scanned.Done {
		return true, result, nil
	}
	worker := certification.Worker{EvidenceOnly: true, DB: d.db, History: d.history, Chain: d.chain, Account: d.account, Observer: d.account, LegacyPage: &page, Target: &target, HeaderBase: page.Anchor, RuleVersion: 1}
	assembled := certification.Progress{Done: true}
	if page.Snapshot.Version != 0 {
		assembled, e = worker.Step(ctx)
	}
	if e != nil {
		return true, result, e
	}
	result.Assembled = assembled.Done
	result.Phase = "legacy_assembling"
	if !assembled.Done {
		return true, result, nil
	}
	var revision uint64
	if e = d.db.View(func(v store.View) error { revision = v.Revision; return nil }); e != nil {
		return true, result, e
	}
	_, e = d.db.Update(revision, func(tx *store.Tx) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		if pending {
			if e := registry.StageLegacyPendingComplete(tx, d.chain); e != nil {
				return e
			}
		} else if e := registry.StageLegacyWorkComplete(tx, d.chain); e != nil {
			return e
		}
		return certification.RetireLegacyWork(tx)
	})
	result.Phase = "legacy_complete"
	return true, result, e
}

type scanStartReader struct {
	registry.RegistryScriptReader
	ref registry.SnapshotRefV2
}

func (r scanStartReader) Ref() registry.SnapshotRefV2 { return r.ref }
