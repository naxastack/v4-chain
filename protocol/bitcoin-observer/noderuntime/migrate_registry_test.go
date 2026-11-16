package noderuntime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"encoding/hex"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/statemigration"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
)

func migrationFixture(t *testing.T) (MigrationOptions, statemigration.Stamp) {
	return migrationFixtureReceipt(t, false)
}
func migrationFixtureReceipt(t *testing.T, receipt bool) (MigrationOptions, statemigration.Stamp) {
	t.Helper()
	return migrationFixtureAt(t, t.TempDir(), "", receipt)
}
func migrationFixtureAt(t *testing.T, root, prefix string, receipt bool) (MigrationOptions, statemigration.Stamp) {
	t.Helper()
	o := MigrationOptions{SourceDir: filepath.Join(root, prefix+"old-observer"), TargetDir: filepath.Join(root, prefix+"new-observer"), QuotaRoot: root, ChainID: "naxa-test", Account: "observer", Check: true}
	page := driverPage()
	db, e := store.Open(o.SourceDir, observerStoreConfig(Config{ChainID: o.ChainID, Account: o.Account}, page))
	if e != nil {
		t.Fatal(e)
	}
	d, e := newDriver(db, &driverSource{}, o.ChainID, o.Account)
	if e != nil {
		t.Fatal(e)
	}
	index, e := registry.NewIndex(o.ChainID, page)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = d.step(context.Background(), index, page.Tip); e != nil {
		t.Fatal(e)
	}
	transport := migrationTransport{receipt: receipt}
	sendErr := d.queue.ProcessOne(context.Background(), transport)
	if receipt && sendErr != nil {
		t.Fatal(sendErr)
	}
	if !receipt && sendErr == nil {
		t.Fatal("lost response not simulated")
	}
	stamp, e := statemigration.Inspect(context.Background(), db)
	if e != nil {
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	return o, stamp
}
func unitMigrationHooks() migrationHooks {
	return migrationHooks{quota: func(string, string, string, uint64) error { return nil }}
}
func TestOfflineMigrationCheckReservesTargetAndApplyPublishesOnlyCompleteBinding(t *testing.T) {
	o, before := migrationFixture(t)
	ctx := context.Background()
	report, e := migrateRegistryState(ctx, o, unitMigrationHooks())
	if e != nil || report.Complete || report.BindingPublished {
		t.Fatal(report, e)
	}
	local, _ := registry.RefFromWire(emptyRuntimeRef(t))
	cfg := observerStoreConfig(Config{ChainID: o.ChainID, Account: o.Account}, registry.PageFromV2(local))
	target, e := store.Open(o.TargetDir, cfg)
	if e != nil {
		t.Fatal(e)
	}
	if e = statemigration.EnsureOperational(target, nil); !errors.Is(e, statemigration.ErrIncomplete) {
		t.Fatal(e)
	}
	target.Close()
	o.Check = false
	o.Apply = true
	report, e = migrateRegistryState(ctx, o, unitMigrationHooks())
	if e != nil || !report.Complete || !report.BindingPublished || report.CopiedRecords != before.Records {
		t.Fatal(report, e)
	}
	source, e := store.OpenRecordedExisting(o.SourceDir)
	if e != nil {
		t.Fatal(e)
	}
	after, e := statemigration.Inspect(ctx, source)
	if e != nil || after != before {
		t.Fatal("source changed", after, e)
	}
	defer source.Close()
	path, stamp, e := resolveObserverDBPath(Config{ChainID: o.ChainID, Account: o.Account, QuotaRoot: o.QuotaRoot}, o.SourceDir, cfg)
	if e != nil || path != o.TargetDir || stamp == nil || *stamp != before.ID {
		t.Fatal(path, stamp, e)
	}
	target, e = store.Open(path, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer target.Close()
	if e = statemigration.EnsureOperational(target, stamp); e != nil {
		t.Fatal(e)
	}
	if e = source.View(func(v store.View) error {
		return target.View(func(dst store.View) error {
			return v.ForEach(nil, func(k, b []byte) error {
				copied, e := dst.Get(k)
				if e != nil {
					return e
				}
				if !bytes.Equal(copied, b) {
					t.Fatalf("changed original key %q", k)
				}
				return nil
			})
		})
	}); e != nil {
		t.Fatal(e)
	}
	target.View(func(v store.View) error {
		base, e := registry.LegacyBaseFrom(v, o.ChainID)
		if e != nil || base == nil || base.Verified || base.WorkComplete {
			t.Fatal(base, e)
		}
		return nil
	})
}
func TestOfflineMigrationFailureKeepsOldStartupAndResumes(t *testing.T) {
	o, before := migrationFixture(t)
	o.Check = false
	o.Apply = true
	injected := errors.New("simulated ENOSPC after staging")
	hooks := unitMigrationHooks()
	hooks.beforeCommit = func(*store.Tx) error { return injected }
	report, e := migrateRegistryState(context.Background(), o, hooks)
	if !errors.Is(e, injected) || report.BindingPublished {
		t.Fatal(report, e)
	}
	local, _ := registry.RefFromWire(emptyRuntimeRef(t))
	cfg := observerStoreConfig(Config{ChainID: o.ChainID, Account: o.Account}, registry.PageFromV2(local))
	path, expected, e := resolveObserverDBPath(Config{ChainID: o.ChainID, Account: o.Account, QuotaRoot: o.QuotaRoot}, o.SourceDir, cfg)
	if e != nil || path != o.SourceDir || expected != nil {
		t.Fatal(path, expected, e)
	}
	source, e := store.OpenRecordedExisting(o.SourceDir)
	if e != nil {
		t.Fatal(e)
	}
	after, e := statemigration.Inspect(context.Background(), source)
	source.Close()
	if e != nil || after != before {
		t.Fatal(after, e)
	}
	report, e = migrateRegistryState(context.Background(), o, unitMigrationHooks())
	if e != nil || !report.Complete || !report.BindingPublished {
		t.Fatal(report, e)
	}
}
func TestOfflineMigrationRejectsWrongDomainAndUnboundedRoot(t *testing.T) {
	o, _ := migrationFixture(t)
	wrong := o
	wrong.Account = "another-observer"
	if _, e := migrateRegistryState(context.Background(), wrong, unitMigrationHooks()); e == nil {
		t.Fatal("wrong account domain accepted")
	}
	if _, e := MigrateRegistryState(context.Background(), o); e == nil {
		t.Fatal("ordinary temporary root treated as <=1GiB limited mount")
	}

}

type migrationTransport struct{ receipt bool }

func (migrationTransport) Check(context.Context, outbox.Item) error { return nil }
func (migrationTransport) Receipt(context.Context, outbox.Item) ([]byte, bool, error) {
	return nil, false, nil
}
func (t migrationTransport) Submit(context.Context, outbox.Item) ([]byte, error) {
	if t.receipt {
		return []byte("original-ack"), nil
	}
	return nil, errors.New("response lost after submit")
}
func TestOfflineMigrationPreservesReceiptsAndFence(t *testing.T) {
	o, _ := migrationFixtureReceipt(t, true)
	db, e := store.OpenRecordedExisting(o.SourceDir)
	if e != nil {
		t.Fatal(e)
	}
	var revision uint64
	db.View(func(v store.View) error { revision = v.Revision; return nil })
	if _, e = db.Update(revision, func(tx *store.Tx) error {
		return tx.Put([]byte("recovery/v1/fence"), []byte(`{"Reason":"manual recovery","Revision":1}`))
	}); e != nil {
		t.Fatal(e)
	}
	before, e := statemigration.Inspect(context.Background(), db)
	if e != nil {
		t.Fatal(e)
	}
	db.Close()
	o.Check = false
	o.Apply = true
	report, e := migrateRegistryState(context.Background(), o, unitMigrationHooks())
	if e != nil || !report.Complete || !report.Frozen {
		t.Fatal(report, e)
	}
	target, e := store.OpenRecordedExisting(o.TargetDir)
	if e != nil {
		t.Fatal(e)
	}
	defer target.Close()
	target.View(func(v store.View) error {
		raw, e := v.Get([]byte("recovery/v1/fence"))
		if e != nil || string(raw) != `{"Reason":"manual recovery","Revision":1}` {
			t.Fatal(string(raw), e)
		}
		return nil
	})
	source, e := store.OpenRecordedExisting(o.SourceDir)
	if e != nil {
		t.Fatal(e)
	}
	defer source.Close()
	after, e := statemigration.Inspect(context.Background(), source)
	if e != nil || after != before {
		t.Fatal(after, e)
	}
}
func TestMigratedLegacyProgressFinishesBeforeV2Work(t *testing.T) {
	ctx := context.Background()
	o, _ := migrationFixture(t)
	o.Check = false
	o.Apply = true
	if _, e := migrateRegistryState(ctx, o, unitMigrationHooks()); e != nil {
		t.Fatal(e)
	}
	chain, e := leveldb.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer chain.Close()
	ref := emptyRuntimeRef(t)
	script := driverPage().Controls[0]
	entry := core.Entry{Recipient: "alice", Script: script, CustodyKeyID: "old", DerivationReference: "old-path", GenerationReference: "old-proof", KeyEpoch: 1, RuleVersion: 1}
	cfg := core.Config{Enabled: true, ChainID: o.ChainID, Network: "regtest", Genesis: ref.State.BitcoinGenesis, ScanAnchor: core.Point{Hash: ref.ScanAnchor.Hash}, Generators: []string{"generator"}, MaxAddresses: 100, Entries: []core.Entry{entry}, ControlScripts: [][]byte{script}}
	if e = core.Init(chain, cfg, nil); e != nil {
		t.Fatal(e)
	}
	at := core.Block{Height: 1, Hash: bytes.Repeat([]byte{9}, 32)}
	request, e := core.Request(chain, o.ChainID, "alice", at)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = core.Finalize(chain, o.ChainID, "generator", request.Record.RequestID, entry, at, &core.Point{Hash: ref.ScanAnchor.Hash}, 1, true); e != nil {
		t.Fatal(e)
	}
	point, _ := hex.DecodeString("0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798")
	root := core.AddressRoot{WalletID: ref.State.WalletId, RootID: bytes.Repeat([]byte{2}, 32), Point: point, ChainCode: bytes.Repeat([]byte{3}, 32), Epoch: 1}
	policy := core.AddressPolicy{Format: 2, ChainID: o.ChainID, Network: "regtest", Genesis: ref.State.BitcoinGenesis, Root: root, GenerationRule: 1, Enabled: true}
	if e = core.ConfigureAddressPolicy(chain, policy, 0); e != nil {
		t.Fatal(e)
	}
	if e = core.MigrateApprovedLegacy(chain, func(s string) ([]byte, error) { return []byte(s), nil }); e != nil {
		t.Fatal(e)
	}
	manifest, e := core.CaptureManifestV2(chain)
	if e != nil {
		t.Fatal(e)
	}
	ref.State = rw.StateFromCore(manifest, root.WalletID, 1)
	ref.NaxaHeight = 10
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	target, e := store.OpenRecordedExisting(o.TargetDir)
	if e != nil {
		t.Fatal(e)
	}
	defer target.Close()
	d, e := newDriver(target, &driverSource{}, o.ChainID, o.Account)
	if e != nil {
		t.Fatal(e)
	}
	defer d.closeRegistry()
	if e = d.setRegistryV2(&publicRegistrySource{db: chain, ref: ref}, func(b []byte) (string, error) { return string(b), nil }); e != nil {
		t.Fatal(e)
	}
	first, e := d.stepV2(ctx, ref, registry.Point{Hash: ref.ScanAnchor.Hash})
	if e != nil || first.Phase != "legacy_complete" {
		t.Fatal(first, e)
	}
	for i := 0; i < 4; i++ {
		if _, e = d.stepV2(ctx, ref, registry.Point{Hash: ref.ScanAnchor.Hash}); e != nil {
			t.Fatal(e)
		}
	}
	target.View(func(v store.View) error {
		base, e := registry.LegacyBaseFrom(v, o.ChainID)
		if e != nil || base == nil || !base.Verified || !base.WorkComplete {
			t.Fatal(base, e)
		}
		return nil
	})
	views, e := d.v2.PendingViews(ctx)
	if e != nil || len(views) != 0 {
		t.Fatal(views, e)
	}
}

func TestMigrationRetainsEarlierActiveProofSnapshot(t *testing.T) {
	root := t.TempDir()
	o := MigrationOptions{SourceDir: filepath.Join(root, "old-observer"), TargetDir: filepath.Join(root, "new-observer"), QuotaRoot: root, ChainID: "naxa-test", Account: "observer", Apply: true}
	page := driverPage()
	script := append([]byte{0, 20}, bytes.Repeat([]byte{2}, 20)...)
	page.Controls = append(page.Controls, script)
	page.Snapshot.ControlDigest = registry.Digest(page.Snapshot.Genesis, page.Controls)
	source, e := store.Open(o.SourceDir, observerStoreConfig(Config{ChainID: o.ChainID, Account: o.Account}, page))
	if e != nil {
		t.Fatal(e)
	}
	driver, e := newDriver(source, &driverSource{}, o.ChainID, o.Account)
	if e != nil {
		t.Fatal(e)
	}
	index, e := registry.NewIndex(o.ChainID, page)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = driver.step(context.Background(), index, page.Tip); e != nil {
		t.Fatal(e)
	}
	page.Snapshot.Height = 2
	page.Snapshot.BlockID = bytes.Repeat([]byte{2}, 32)
	page.Snapshot.Version = 2
	page.Total = 2
	page.Addresses = append(page.Addresses, registry.Address{ID: 2, Recipient: "bob", Script: script, Status: "Registered", ScanStartBlock: page.Anchor})
	var rev uint64
	source.View(func(v store.View) error { rev = v.Revision; return nil })
	if _, e = registry.InstallSnapshot(source, rev, o.ChainID, page); e != nil {
		t.Fatal(e)
	}
	source.Close()
	if _, e = migrateRegistryState(context.Background(), o, unitMigrationHooks()); e != nil {
		t.Fatal(e)
	}
	target, e := store.OpenRecordedExisting(o.TargetDir)
	if e != nil {
		t.Fatal(e)
	}
	defer target.Close()
	target.View(func(v store.View) error {
		base, e := registry.LegacyBaseFrom(v, o.ChainID)
		if e != nil || base == nil || base.Pending == nil || base.Pending.Snapshot.Page.Snapshot.Version != 1 || base.Snapshot.Page.Snapshot.Version != 2 || base.PendingComplete || base.WorkComplete {
			t.Fatal(base, e)
		}
		return nil
	})
}
func TestMigrationCompleteWithoutBindingCanPublishOnRetry(t *testing.T) {
	o, _ := migrationFixture(t)
	o.Check = false
	o.Apply = true
	injected := errors.New("crash before binding")
	hooks := unitMigrationHooks()
	hooks.beforeBinding = func() error { return injected }
	report, e := migrateRegistryState(context.Background(), o, hooks)
	if !errors.Is(e, injected) || !report.Complete || report.BindingPublished {
		t.Fatal(report, e)
	}
	if _, e = os.Stat(bindingPath(o.QuotaRoot, o.SourceDir)); !os.IsNotExist(e) {
		t.Fatal("premature binding", e)
	}
	report, e = migrateRegistryState(context.Background(), o, unitMigrationHooks())
	if e != nil || !report.Complete || !report.BindingPublished {
		t.Fatal(report, e)
	}
	path := bindingPath(o.QuotaRoot, o.SourceDir)
	binding, e := readBinding(path)
	if e != nil {
		t.Fatal(e)
	}
	binding.Account = "wrong-account"
	raw, _ := json.Marshal(binding)
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	local, _ := registry.RefFromWire(emptyRuntimeRef(t))
	cfg := observerStoreConfig(Config{ChainID: o.ChainID, Account: o.Account}, registry.PageFromV2(local))
	if _, _, e = resolveObserverDBPath(Config{ChainID: o.ChainID, Account: o.Account, QuotaRoot: o.QuotaRoot}, o.SourceDir, cfg); e == nil {
		t.Fatal("wrong-principal binding accepted")
	}
}
func TestMigrationSourceLockAndUnknownNamespaceAreRejected(t *testing.T) {
	o, _ := migrationFixture(t)
	source, e := store.OpenRecordedExisting(o.SourceDir)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = migrateRegistryState(context.Background(), o, unitMigrationHooks()); e == nil {
		t.Fatal("source lock bypassed")
	}
	var revision uint64
	source.View(func(v store.View) error { revision = v.Revision; return nil })
	source.Update(revision, func(tx *store.Tx) error { return tx.Put([]byte("unrecognized/future"), []byte("must not discard")) })
	source.Close()
	if _, e = migrateRegistryState(context.Background(), o, unitMigrationHooks()); e == nil {
		t.Fatal("unknown origin silently copied")
	}
}
