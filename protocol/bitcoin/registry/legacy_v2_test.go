package registry

import (
	"bytes"
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	"testing"
)

func legacyCanon(s string) ([]byte, error) { return []byte(s), nil }
func TestLegacyMigrationPreservesIDsAndFutureFinalizers(t *testing.T) {
	s, p, at := derivedFixture(t)
	_, c, _ := fixture(t)
	initRegistry(t, s, c)
	alice, e := Request(s, c.ChainID, "alice", at)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Finalize(s, c.ChainID, "generator", alice.Record.RequestID, c.Entries[0], at, head(), 1, true); e != nil {
		t.Fatal(e)
	}
	legacyBefore, e := Export(s)
	if e != nil {
		t.Fatal(e)
	}
	if e = MigrateApprovedLegacy(s, legacyCanon); e != nil {
		t.Fatal(e)
	}
	legacyAfter, _ := Export(s)
	if !bytes.Equal(legacyBefore, legacyAfter) {
		t.Fatal("migration rewrote V1")
	}
	entry, found, e := LegacyEntryForOwner(s, []byte("bob"))
	if e != nil || !found || entry.Recipient != "bob" {
		t.Fatal(entry, found, e)
	}
	if _, e = RequestDerived(s, p.ChainID, []byte("bob"), at, p.Root, testPublicDeriver{}); !errors.Is(e, ErrConflict) {
		t.Fatal("legacy owner assigned a second address", e)
	}
	chris, e := RequestDerived(s, p.ChainID, []byte("chris"), at, p.Root, testPublicDeriver{})
	if e != nil || chris.RequestID != 101 || chris.AllocationIndex != 0 {
		t.Fatal(chris, e)
	}
	chris, e = FinalizeDerived(s, p.ChainID, []byte("chris"), chris.RequestID, at, p.Root, testPublicDeriver{}, head(), 1, true)
	if e != nil || chris.Registration.ID != 101 {
		t.Fatal(chris, e)
	}
	bob, e := Request(s, c.ChainID, "bob", at)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Finalize(s, c.ChainID, "generator", bob.Record.RequestID, c.Entries[1], at, head(), 1, true); e != nil {
		t.Fatal(e)
	}
	if e = SyncLegacyRegistry(s, 2); e != nil {
		t.Fatal(e)
	}
	old, e := LookupLegacyProjection(s, c.Entries[1].Script)
	if e != nil || old == nil || old.Record.RequestID != 2 || old.Record.Registration.ID != 2 {
		t.Fatal(old, e)
	}
	before, _ := CaptureManifestV2(s)
	if before.RegistrationCount != 3 || before.LegacyRegistrations != 2 || before.ControlCount != 4 {
		t.Fatal(before)
	}
	if e = SyncLegacyRegistry(s, 2); e != nil {
		t.Fatal(e)
	}
	after, _ := CaptureManifestV2(s)
	if !same(before, after) {
		t.Fatal("sync not idempotent")
	}
	raw, e := ExportDerivedState(s)
	if e != nil {
		t.Fatal(e)
	}
	oldraw, e := Export(s)
	if e != nil {
		t.Fatal(e)
	}
	dst, e := leveldb.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer dst.Close()
	if e = Init(dst, c, oldraw); e != nil {
		t.Fatal(e)
	}
	if e = ImportDerivedState(dst, raw); e != nil {
		t.Fatal(e)
	}
	restored, e := ExportDerivedState(dst)
	if e != nil || !bytes.Equal(raw, restored) {
		t.Fatal("mixed state restore changed bytes", e)
	}
}
func TestLegacyMigrationCanonicalCollisionIsAtomic(t *testing.T) {
	s, _, _ := derivedFixture(t)
	_, c, _ := fixture(t)
	initRegistry(t, s, c)
	before, _ := CaptureManifestV2(s)
	if e := MigrateApprovedLegacy(s, func(string) ([]byte, error) { return []byte("same"), nil }); e == nil {
		t.Fatal("canonical account collision accepted")
	}
	after, _ := CaptureManifestV2(s)
	if !same(before, after) {
		t.Fatal("failed migration leaked state")
	}
}

func TestLegacyDisputeSynchronizesWithoutDroppingControl(t *testing.T) {
	s, _, at := derivedFixture(t)
	_, cfg, _ := fixture(t)
	initRegistry(t, s, cfg)
	req, e := Request(s, cfg.ChainID, "alice", at)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Finalize(s, cfg.ChainID, "generator", req.Record.RequestID, cfg.Entries[0], at, head(), 1, true); e != nil {
		t.Fatal(e)
	}
	if e = MigrateApprovedLegacy(s, legacyCanon); e != nil {
		t.Fatal(e)
	}
	if e = SyncLegacyRegistry(s, 2); e != nil {
		t.Fatal(e)
	}
	b, e := LookupLegacyProjection(s, cfg.Entries[0].Script)
	if e != nil || b == nil || b.Record.Registration == nil {
		t.Fatal(b, e)
	}
	if yes, e := ControlledDerived(s, cfg.Entries[0].Script); e != nil || !yes {
		t.Fatal("registration dropped control", e)
	}
	if _, e = ExportDerivedState(s); e != nil {
		t.Fatal(e)
	}
}
