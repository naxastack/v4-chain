package noderuntime

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dydxprotocol/v4-chain/bitcoin-observer/backfill"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/certification"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/headerfeed"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/statemigration"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

type MigrationOptions struct {
	SourceDir, TargetDir, QuotaRoot, ChainID, Account string
	Check, Apply                                      bool
}
type MigrationReport struct {
	Source, Target, Binding, SourceDigest string
	Records, CopiedRecords                uint32
	Bytes, CopiedBytes                    uint64
	LegacyVersion                         uint64
	Frozen, Complete, BindingPublished    bool
}
type migrationHooks struct {
	quota         func(string, string, string, uint64) error
	beforeCommit  func(*store.Tx) error
	beforeBinding func() error
}

func MigrateRegistryState(ctx context.Context, o MigrationOptions) (MigrationReport, error) {
	return migrateRegistryState(ctx, o, migrationHooks{quota: checkMigrationQuota})
}
func migrationPaths(o MigrationOptions) error {
	if o.Check == o.Apply || o.ChainID == "" || len(o.ChainID) > 128 || o.Account == "" || len(o.Account) > 128 {
		return store.ErrConfig
	}
	for _, p := range []string{o.SourceDir, o.TargetDir, o.QuotaRoot} {
		if !filepath.IsAbs(p) || filepath.Clean(p) != p {
			return store.ErrConfig
		}
	}
	if o.SourceDir == o.TargetDir || filepath.Dir(o.SourceDir) != o.QuotaRoot || filepath.Dir(o.TargetDir) != o.QuotaRoot {
		return store.ErrConfig
	}
	for _, p := range []string{o.SourceDir, o.QuotaRoot} {
		resolved, e := filepath.EvalSymlinks(p)
		if e != nil || resolved != p {
			return store.ErrConfig
		}
	}
	if info, e := os.Lstat(o.TargetDir); e == nil {
		resolved, e := filepath.EvalSymlinks(o.TargetDir)
		if e != nil || resolved != o.TargetDir || !info.IsDir() {
			return store.ErrConfig
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	return nil
}
func auditMigrationSource(ctx context.Context, source *store.Store, o MigrationOptions) (registry.SavedSnapshot, []registry.LegacyWork, bool, error) {
	saved, e := registry.ReadSnapshot(source, o.ChainID)
	if e != nil {
		return saved, nil, false, e
	}
	if saved.Format != 1 || saved.Page.V2 != nil {
		return saved, nil, false, registry.ErrSnapshot
	}
	cfg, e := source.RecordedConfig()
	if e != nil {
		return saved, nil, false, e
	}
	expected := observerStoreConfig(Config{ChainID: o.ChainID, Account: o.Account}, saved.Page)
	if cfg.Domain != expected.Domain || cfg.Limits.MaxRecords > 100000 {
		return saved, nil, false, store.ErrConfig
	}
	if _, e = history.New(source); e != nil {
		return saved, nil, false, e
	}
	if _, e = outbox.New(source, o.Account); e != nil {
		return saved, nil, false, e
	}
	if e = headerfeed.Audit(ctx, source, o.Account); e != nil {
		return saved, nil, false, e
	}
	frozen := false
	e = source.View(func(v store.View) error {
		if err := safety.Check(v); err != nil {
			if !errors.Is(err, safety.ErrRequired) {
				return err
			}
			frozen = true
		}
		if e := backfill.AuditLegacyFrom(ctx, v, saved.Page); e != nil {
			return e
		}
		return v.ForEach(nil, func(k, b []byte) error {
			if e := ctx.Err(); e != nil {
				return e
			}
			for _, prefix := range []string{"registry/v1/", "history/v1/", "headerfeed/v1/", "facts/v1/", "scan/v2/", "assembly/v2/", "certification/v1/", "outbox/v1/", "health/v1/", "recovery/v1/"} {
				if bytes.HasPrefix(k, []byte(prefix)) {
					return nil
				}
			}
			return fmt.Errorf("unsupported source namespace %q: %w", strings.SplitN(string(k), "/", 2)[0], store.ErrCorrupt)
		})
	})
	if e != nil {
		return saved, nil, false, e
	}
	var resume *certification.LegacyResume
	e = source.View(func(v store.View) error {
		var e error
		resume, e = certification.LegacyResumeFrom(v, o.ChainID)
		return e
	})
	if e != nil {
		return saved, nil, false, e
	}
	var pending []registry.LegacyWork
	if resume != nil {
		page := saved.Page
		if resume.Version != page.Snapshot.Version {
			if resume.Version > page.Snapshot.Version {
				return saved, nil, false, registry.ErrSnapshot
			}
			older, e := registry.FindLegacySnapshot(source, o.ChainID, resume.Version, resume.Controls)
			if e != nil {
				return saved, nil, false, e
			}
			page = older.Page
			pending = append(pending, registry.LegacyWork{Snapshot: older, Target: resume.Target})
		}
		if e = source.View(func(v store.View) error { return backfill.AuditLegacyFrom(ctx, v, page) }); e != nil {
			return saved, nil, false, e
		}
		if e = certification.AuditLegacy(ctx, source, o.ChainID, o.Account, page); e != nil {
			return saved, nil, false, e
		}
	}
	return saved, pending, frozen, nil
}
func migrateRegistryState(ctx context.Context, o MigrationOptions, h migrationHooks) (report MigrationReport, err error) {
	if e := ctx.Err(); e != nil {
		return report, e
	}
	if e := migrationPaths(o); e != nil {
		return report, e
	}
	if h.quota == nil {
		return report, store.ErrConfig
	}
	if e := h.quota(o.QuotaRoot, o.SourceDir, o.TargetDir, 32<<20); e != nil {
		return report, e
	}
	source, e := store.OpenRecordedExisting(o.SourceDir)
	if e != nil {
		return report, e
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	saved, pending, frozen, e := auditMigrationSource(ctx, source, o)
	if e != nil {
		return report, e
	}
	stamp, e := statemigration.Inspect(ctx, source)
	if e != nil {
		return report, e
	}
	targetConfig := observerStoreConfigV2(Config{ChainID: o.ChainID, Account: o.Account}, saved.Page.Snapshot.Genesis)
	if e = os.Mkdir(o.TargetDir, 0700); e != nil && !os.IsExist(e) {
		return report, e
	}
	target, e := store.Open(o.TargetDir, targetConfig)
	if e != nil {
		return report, e
	}
	defer func() { err = errors.Join(err, target.Close()) }()
	binding := observerBinding{Format: 2, Source: o.SourceDir, Target: o.TargetDir, QuotaRoot: o.QuotaRoot, Chain: o.ChainID, Account: o.Account, Config: targetConfig, SourceStamp: stamp.ID}
	body, _ := json.Marshal(binding)
	owner := sha256.Sum256(append([]byte("naxa/observer/migration/owner/v2\x00"), body...))
	state, e := statemigration.Prepare(ctx, target, stamp, owner)
	if e != nil {
		return report, e
	}
	remaining := stamp.Bytes - state.CopiedBytes
	if remaining > (1<<30-32<<20)/2 {
		return report, store.ErrBudget
	}
	if e = h.quota(o.QuotaRoot, o.SourceDir, o.TargetDir, 32<<20+2*remaining); e != nil {
		return report, e
	}
	report = MigrationReport{Source: o.SourceDir, Target: o.TargetDir, Binding: bindingPath(o.QuotaRoot, o.SourceDir), SourceDigest: fmt.Sprintf("%x", stamp.ID), Records: stamp.Records, Bytes: stamp.Bytes, CopiedRecords: state.CopiedRecords, CopiedBytes: state.CopiedBytes, LegacyVersion: saved.Page.Snapshot.Version, Frozen: frozen, Complete: state.Complete}
	if o.Check {
		return report, nil
	}
	options := statemigration.Options{Context: owner, ExtraKeys: registry.LegacyBaseAuxKeys(), BeforeCommit: h.beforeCommit, Finalize: func(tx *store.Tx) error {
		return registry.StageLegacyBase(tx, o.ChainID, stamp.ID, stamp.Config.Domain, stamp.Revision, pending...)
	}}
	state, e = statemigration.Transfer(ctx, source, target, stamp, options)
	report.CopiedRecords = state.CopiedRecords
	report.CopiedBytes = state.CopiedBytes
	report.Complete = state.Complete
	if e != nil {
		return report, e
	}
	if h.beforeBinding != nil {
		if e = h.beforeBinding(); e != nil {
			return report, e
		}
	}
	if e = ctx.Err(); e != nil {
		return report, e
	}
	if e = publishObserverBinding(binding); e != nil {
		return report, e
	}
	report.BindingPublished = true
	return report, nil
}
