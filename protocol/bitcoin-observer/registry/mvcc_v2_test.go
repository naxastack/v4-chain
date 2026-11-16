package registry

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
	"path/filepath"
	"testing"
)

func emptyWireRef(t *testing.T) rw.RegistrySnapshotRefV2 {
	t.Helper()
	r := cacheRef()
	m, e := core.InitialPublicManifest(r.Manifest, bytes.Repeat([]byte{7}, 32), 1)
	if e != nil {
		t.Fatal(e)
	}
	ref := rw.RegistrySnapshotRefV2{State: rw.StateFromCore(m, bytes.Repeat([]byte{7}, 32), 1), NaxaHeight: r.Height, NaxaBlockId: r.BlockID, ScanAnchor: rw.RegistryHeaderV2{Hash: r.Anchor.Hash}, AcceptedTip: rw.RegistryHeaderV2{Hash: r.Anchor.Hash}, DigestAlgorithm: rw.DigestAlgorithmV2}
	ref.SnapshotDigest, e = rw.SnapshotDigest(ref)
	if e != nil {
		t.Fatal(e)
	}
	return ref
}
func TestMVCCEmptyInstallAtomicVisibilityRestartAndLocator(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "db")
	db, e := store.Open(path, durableConfig())
	if e != nil {
		t.Fatal(e)
	}
	idx, e := NewRegistryDB(db, func(b []byte) (string, error) { return string(b), nil })
	if e != nil {
		t.Fatal(e)
	}
	ref := emptyWireRef(t)
	id, e := idx.BeginInstall(ctx, ref, nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = idx.OpenActive(ctx); e == nil {
		t.Fatal("staging became visible")
	}
	if e = idx.Activate(ctx, id); e != nil {
		t.Fatal(e)
	}
	pin, e := idx.OpenActive(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer pin.Close()
	if _, ok, e := pin.Lookup(ctx, []byte{0x51, 32}); e != nil || ok {
		t.Fatal(ok, e)
	}
	ref.NaxaHeight++
	ref.NaxaBlockId = bytes.Repeat([]byte{9}, 32)
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	next, e := idx.BeginInstall(ctx, ref, pin)
	if e != nil || next != id {
		t.Fatal(next, id, e)
	}
	if e = idx.Activate(ctx, next); e != nil {
		t.Fatal(e)
	}
	if pin.Ref().Height != 1 {
		t.Fatal("old pin mutated")
	}
	pin.Close()
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	db, e = store.Open(path, durableConfig())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	idx, _ = NewRegistryDB(db, func(b []byte) (string, error) { return string(b), nil })
	reopened, e := idx.OpenActive(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer reopened.Close()
	if reopened.Ref().Height != 2 {
		t.Fatal("locator refresh lost")
	}
}

type publicTestDeriver struct{}

func (publicTestDeriver) Derive(root core.AddressRoot, path []uint32) ([]byte, error) {
	h := sha256.Sum256(binary.BigEndian.AppendUint32(bytes.Clone(root.Point), path[1]))
	return append([]byte{0x51, 32}, h[:]...), nil
}
func TestMVCCIncrementalPendingRegistrationAndBadPage(t *testing.T) {
	ctx := context.Background()
	source, e := leveldb.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer source.Close()
	ref := emptyWireRef(t)
	point, _ := hex.DecodeString("0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798")
	root := core.AddressRoot{WalletID: ref.State.WalletId, RootID: bytes.Repeat([]byte{2}, 32), Point: point, ChainCode: bytes.Repeat([]byte{3}, 32), Epoch: 1}
	policy := core.AddressPolicy{Format: 2, ChainID: "naxa", Network: "regtest", Genesis: ref.State.BitcoinGenesis, Root: root, GenerationRule: 1, Enabled: true}
	if e = core.ConfigureAddressPolicy(source, policy, 0); e != nil {
		t.Fatal(e)
	}
	config := durableConfig()
	config.Limits.MaxRecords = 1000
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), config)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	idx, _ := NewRegistryDB(db, func(b []byte) (string, error) { return string(b), nil })
	snapshot := func() rw.RegistrySnapshotRefV2 {
		m, e := core.CaptureManifestV2(source)
		if e != nil {
			t.Fatal(e)
		}
		r := ref
		r.State = rw.StateFromCore(m, root.WalletID, 1)
		r.NaxaHeight = m.Revision + 1
		r.SnapshotDigest, _ = rw.SnapshotDigest(r)
		return r
	}
	install := func(r rw.RegistrySnapshotRefV2, base *PinnedReader) *PinnedReader {
		id, e := idx.BeginInstall(ctx, r, base)
		if e != nil {
			t.Fatal(e)
		}
		after := uint64(0)
		if base != nil {
			after = base.Ref().Manifest.Revision
		}
		if after < r.State.Revision {
			page, e := core.PagePublicRevisions(source, r.State.Core(), after, 128)
			if e != nil {
				t.Fatal(e)
			}
			ev := make([]rw.PublicRegistryRevisionV2, len(page.Events))
			for i, v := range page.Events {
				ev[i] = rw.RevisionFromCore(v)
			}
			if e = idx.ApplyPage(ctx, id, ev); e != nil {
				t.Fatal(e)
			}
		}
		if e = idx.Activate(ctx, id); e != nil {
			t.Fatal(e)
		}
		pin, e := idx.OpenActive(ctx)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { pin.Close() })
		return pin
	}
	empty := install(snapshot(), nil)
	at := core.Block{Height: 1, Hash: bytes.Repeat([]byte{9}, 32)}
	binding, e := core.RequestDerived(source, "naxa", []byte("alice"), at, root, publicTestDeriver{})
	if e != nil {
		t.Fatal(e)
	}
	pending := install(snapshot(), empty)
	if ok, e := empty.Controlled(ctx, binding.Script); e != nil || ok {
		t.Fatal("old pin saw new control", e)
	}
	if ok, e := pending.Controlled(ctx, binding.Script); e != nil || !ok {
		t.Fatal("pending control omitted", e)
	}
	if _, ok, e := pending.Lookup(ctx, binding.Script); e != nil || ok {
		t.Fatal("pending registration visible", e)
	}
	head := &core.Point{Height: 2, Hash: bytes.Repeat([]byte{9}, 32)}
	ref.AcceptedTip = rw.RegistryHeaderV2{Height: 3, Hash: bytes.Repeat([]byte{8}, 32)}
	if _, e = core.FinalizeDerived(source, "naxa", []byte("alice"), binding.RequestID, at, root, publicTestDeriver{}, head, 1, true); e != nil {
		t.Fatal(e)
	}
	target := snapshot()
	id, e := idx.BeginInstall(ctx, target, pending)
	if e != nil {
		t.Fatal(e)
	}
	page, e := core.PagePublicRevisions(source, target.State.Core(), pending.Ref().Manifest.Revision, 128)
	if e != nil {
		t.Fatal(e)
	}
	wire := rw.RevisionFromCore(page.Events[0])
	bad := wire
	bad.EventDigest = bytes.Repeat([]byte{88}, 32)
	if e = idx.ApplyPage(ctx, id, []rw.PublicRegistryRevisionV2{bad}); e == nil {
		t.Fatal("bad event accepted")
	}
	if e = idx.Activate(ctx, id); e == nil {
		t.Fatal("incomplete install activated")
	}
	if e = idx.ApplyPage(ctx, id, []rw.PublicRegistryRevisionV2{wire}); e != nil {
		t.Fatal(e)
	}
	if _, ok, e := pending.Lookup(ctx, binding.Script); e != nil || ok {
		t.Fatal("staged row visible to old pin", e)
	}
	if e = idx.Activate(ctx, id); e != nil {
		t.Fatal(e)
	}
	jobs, next, done, e := pending.BackfillPage(ctx, 0, 128)
	if e != nil || len(jobs) != 0 || !done || next != 1 {
		t.Fatal("pending job leak", jobs, next, done, e)
	}
	registered, e := idx.OpenActive(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer registered.Close()
	if registered.Ref().WorkStart == nil || registered.Ref().WorkStart.Height != 2 || !bytes.Equal(registered.Ref().WorkStart.Hash, head.Hash) {
		t.Fatal("installed scan start lost")
	}
	a, ok, e := registered.Lookup(ctx, binding.Script)
	if e != nil || !ok || a.Recipient != "alice" || a.Status != "Registered" {
		t.Fatal(a, ok, e)
	}
	jobs, next, done, e = registered.BackfillPage(ctx, 0, 128)
	if e != nil || len(jobs) != 1 || jobs[0].RegistrationID != 1 || jobs[0].Anchor.Height != 2 || jobs[0].NextHeight != 2 || !done || next != 2 {
		t.Fatal("missing atomic backfill job", jobs, next, done, e)
	}
	refreshed := registered
	a, ok, e = refreshed.Lookup(ctx, binding.Script)
	if e != nil || !ok || a.Status != "Registered" {
		t.Fatal(a, ok, e)
	}
	a, _, _ = registered.Lookup(ctx, binding.Script)
	if a.Status != "Registered" {
		t.Fatal("new status changed old pin")
	}
	views, e := idx.PendingViews(ctx)
	if e != nil || len(views) != 2 || views[0].ID != pending.id || views[1].ID != registered.id {
		t.Fatal("old pending view discarded", views, e)
	}
	if e = idx.CompleteWork(ctx, views[0].ID); e != nil {
		t.Fatal(e)
	}
	views, e = idx.PendingViews(ctx)
	if e != nil || len(views) != 1 || views[0].ID != registered.id {
		t.Fatal(views, e)
	}
	if ok, e := refreshed.Controlled(ctx, binding.Script); e != nil || !ok {
		t.Fatal("registered control lost")
	}
}

func TestMVCCPinLimitCancellationAndBudgetRollback(t *testing.T) {
	ctx := context.Background()
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), durableConfig())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	idx, _ := NewRegistryDB(db, func(b []byte) (string, error) { return string(b), nil })
	ref := emptyWireRef(t)
	id, e := idx.BeginInstall(ctx, ref, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = idx.Activate(ctx, id); e != nil {
		t.Fatal(e)
	}
	pins := make([]*PinnedReader, 16)
	for i := range pins {
		pins[i], e = idx.OpenActive(ctx)
		if e != nil {
			t.Fatal(e)
		}
	}
	if _, e = idx.OpenActive(ctx); e != ErrPinLimit {
		t.Fatal(e)
	}
	pins[0].Close()
	p, e := idx.OpenActive(ctx)
	if e != nil {
		t.Fatal(e)
	}
	p.Close()
	for _, p := range pins {
		p.Close()
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = idx.BeginInstall(cancelled, ref, nil); e != context.Canceled {
		t.Fatal(e)
	}
	e = idx.update(ctx, func(tx *registryTx) error {
		tx.usage.Bytes = 128 << 20
		return tx.Put([]byte("registry/v2/fill"), []byte("x"))
	})
	if !errors.Is(e, store.ErrBudget) {
		t.Fatal(e)
	}
	if _, e = idx.OpenActive(ctx); e != nil {
		t.Fatal("failed budget write damaged active", e)
	}
}

func TestMVCCInstallationCapAndCancellationPreservePublishedView(t *testing.T) {
	ctx := context.Background()
	config := durableConfig()
	config.Limits.MaxRecords = 1000
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), config)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	idx, _ := NewRegistryDB(db, func(b []byte) (string, error) { return string(b), nil })
	ref := emptyWireRef(t)
	id, e := idx.BeginInstall(ctx, ref, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = idx.Activate(ctx, id); e != nil {
		t.Fatal(e)
	}
	for i := uint64(2); i <= 17; i++ {
		ref.State.PolicyVersion = i
		ref.NaxaHeight = i
		ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
		if _, e = idx.BeginInstall(ctx, ref, nil); e != nil {
			t.Fatal(i, e)
		}
	}
	ref.State.PolicyVersion = 18
	ref.NaxaHeight = 18
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	if _, e = idx.BeginInstall(ctx, ref, nil); e != ErrWorkLimit {
		t.Fatal("unbounded pending installations", e)
	}
	pin, e := idx.OpenActive(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer pin.Close()
	if pin.Ref().Height != 1 {
		t.Fatal("unfinished installation changed active")
	}
}

func TestMVCCMixedLegacyAndDerivedIDsAreNotCounts(t *testing.T) {
	ctx := context.Background()
	source, e := leveldb.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer source.Close()
	ref := emptyWireRef(t)
	script := append([]byte{0, 20}, bytes.Repeat([]byte{8}, 20)...)
	entry := core.Entry{Recipient: "alice", Script: script, CustodyKeyID: "old", DerivationReference: "old-path", GenerationReference: "old-proof", KeyEpoch: 1, RuleVersion: 1}
	cfg := core.Config{Enabled: true, ChainID: "naxa", Network: "regtest", Genesis: ref.State.BitcoinGenesis, ScanAnchor: core.Point{Hash: ref.ScanAnchor.Hash}, Generators: []string{"generator"}, MaxAddresses: 100, Entries: []core.Entry{entry}, ControlScripts: [][]byte{script}}
	if e = core.Init(source, cfg, nil); e != nil {
		t.Fatal(e)
	}
	at := core.Block{Height: 1, Hash: bytes.Repeat([]byte{9}, 32)}
	head := &core.Point{Hash: ref.ScanAnchor.Hash}
	requested, e := core.Request(source, "naxa", "alice", at)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = core.Finalize(source, "naxa", "generator", requested.Record.RequestID, entry, at, head, 1, true); e != nil {
		t.Fatal(e)
	}
	point, _ := hex.DecodeString("0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798")
	root := core.AddressRoot{WalletID: ref.State.WalletId, RootID: bytes.Repeat([]byte{2}, 32), Point: point, ChainCode: bytes.Repeat([]byte{3}, 32), Epoch: 1}
	policy := core.AddressPolicy{Format: 2, ChainID: "naxa", Network: "regtest", Genesis: ref.State.BitcoinGenesis, Root: root, GenerationRule: 1, Enabled: true}
	if e = core.ConfigureAddressPolicy(source, policy, 0); e != nil {
		t.Fatal(e)
	}
	if e = core.MigrateApprovedLegacy(source, func(s string) ([]byte, error) { return []byte(s), nil }); e != nil {
		t.Fatal(e)
	}
	b, e := core.RequestDerived(source, "naxa", []byte("bob"), at, root, publicTestDeriver{})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = core.FinalizeDerived(source, "naxa", []byte("bob"), b.RequestID, at, root, publicTestDeriver{}, head, 1, true); e != nil {
		t.Fatal(e)
	}
	m, e := core.CaptureManifestV2(source)
	if e != nil {
		t.Fatal(e)
	}
	ref.State = rw.StateFromCore(m, root.WalletID, 1)
	ref.NaxaHeight = 10
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), durableConfig())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	old := durablePage()
	old.Snapshot.ChainID = "naxa"
	old.Controls = [][]byte{script}
	old.Snapshot.ControlDigest = Digest(old.Snapshot.Genesis, old.Controls)
	old.Addresses[0].Script = script
	if _, e = InstallSnapshot(db, 0, "naxa", old); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Update(1, func(tx *store.Tx) error { return StageLegacyBase(tx, "naxa", [32]byte{1}, [32]byte{2}, 1) }); e != nil {
		t.Fatal(e)
	}
	idx, _ := NewRegistryDB(db, func(b []byte) (string, error) { return string(b), nil })
	id, e := idx.BeginInstall(ctx, ref, nil)
	if e != nil {
		t.Fatal(e)
	}
	page, e := core.PagePublicRevisions(source, m, 0, 128)
	if e != nil {
		t.Fatal(e)
	}
	events := make([]rw.PublicRegistryRevisionV2, len(page.Events))
	for i, v := range page.Events {
		events[i] = rw.RevisionFromCore(v)
	}
	if e = idx.ApplyPage(ctx, id, events); e != nil {
		t.Fatal(e)
	}
	if e = idx.Activate(ctx, id); e != nil {
		t.Fatal(e)
	}
	pin, e := idx.OpenActive(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer pin.Close()
	for _, c := range []struct {
		script []byte
		id     uint64
		owner  string
	}{{script, 1, "alice"}, {b.Script, 101, "bob"}} {
		a, ok, e := pin.Lookup(ctx, c.script)
		if e != nil || !ok || a.ID != c.id || a.Recipient != c.owner {
			t.Fatal(a, ok, e)
		}
	}
	jobs, _, done, e := pin.BackfillPage(ctx, 0, 128)
	if e != nil || !done || len(jobs) != 2 || m.RegistrationCount != 2 {
		t.Fatal(jobs, done, e)
	}
	db.View(func(v store.View) error {
		base, e := LegacyBaseFrom(v, "naxa")
		if e != nil || base == nil || !base.Verified || base.WorkComplete {
			t.Fatal(base, e)
		}
		return nil
	})

}

type emptyInstallSource struct{}

func (emptyInstallSource) ManifestV2(context.Context) (rw.RegistrySnapshotRefV2, error) {
	return rw.RegistrySnapshotRefV2{}, ErrSnapshot
}
func (emptyInstallSource) RevisionsV2(context.Context, rw.RegistrySnapshotRefV2, uint64, uint32) ([]rw.PublicRegistryRevisionV2, uint64, bool, error) {
	return nil, 0, false, ErrSnapshot
}
func TestMVCCFirstIncompleteInstallRecoversOriginalReference(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "db")
	db, e := store.Open(path, durableConfig())
	if e != nil {
		t.Fatal(e)
	}
	idx, _ := NewRegistryDB(db, func(b []byte) (string, error) { return string(b), nil })
	ref := emptyWireRef(t)
	id, e := idx.BeginInstall(ctx, ref, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	db, e = store.Open(path, durableConfig())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	idx, _ = NewRegistryDB(db, func(b []byte) (string, error) { return string(b), nil })
	pending, e := idx.PendingInstallations(ctx)
	if e != nil || len(pending) != 1 || pending[0].ID != id || !bytes.Equal(pending[0].Snapshot.SnapshotDigest, ref.SnapshotDigest) {
		t.Fatal(pending, e)
	}
	if done, e := idx.InstallStep(ctx, emptyInstallSource{}, pending[0].ID, pending[0].Snapshot); e != nil || !done {
		t.Fatal(done, e)
	}
	pending, e = idx.PendingInstallations(ctx)
	if e != nil || len(pending) != 0 {
		t.Fatal(pending, e)
	}
}
