package noderuntime

import (
	"bytes"
	"context"
	"errors"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
	"path/filepath"
	"testing"
)

type fixedV2Source struct{ ref rw.RegistrySnapshotRefV2 }

func (s fixedV2Source) ManifestV2(context.Context) (rw.RegistrySnapshotRefV2, error) {
	return s.ref, nil
}
func (s fixedV2Source) RevisionsV2(context.Context, rw.RegistrySnapshotRefV2, uint64, uint32) ([]rw.PublicRegistryRevisionV2, uint64, bool, error) {
	return nil, 0, false, errors.New("unexpected page for empty manifest")
}
func TestV2DriverEmptyBootstrapAndLocatorRefresh(t *testing.T) {
	ctx := context.Background()
	g := chaincfg.RegressionNetParams.GenesisHash
	wallet := bytes.Repeat([]byte{7}, 32)
	m := core.RegistryManifestV2{Format: 2, ChainID: "naxa-test", Network: "regtest", Genesis: g[:], RootBindingDigest: bytes.Repeat([]byte{1}, 32), PolicyVersion: 1}
	m, e := core.InitialPublicManifest(m, wallet, 1)
	if e != nil {
		t.Fatal(e)
	}
	ref := rw.RegistrySnapshotRefV2{State: rw.StateFromCore(m, wallet, 1), NaxaHeight: 1, NaxaBlockId: bytes.Repeat([]byte{1}, 32), ScanAnchor: rw.RegistryHeaderV2{Hash: g[:]}, AcceptedTip: rw.RegistryHeaderV2{Hash: g[:]}, DigestAlgorithm: rw.DigestAlgorithmV2}
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	local, e := registry.RefFromWire(ref)
	if e != nil {
		t.Fatal(e)
	}
	cfg := observerStoreConfig(validConfig(), registry.PageFromV2(local))
	path := filepath.Join(t.TempDir(), "db")
	db, e := store.Open(path, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	d, e := newDriver(db, &driverSource{}, "naxa-test", "observer")
	if e != nil {
		t.Fatal(e)
	}
	defer d.closeRegistry()
	if e = d.setRegistryV2(fixedV2Source{ref}, func(b []byte) (string, error) { return string(b), nil }); e != nil {
		t.Fatal(e)
	}
	got, e := d.stepV2(ctx, ref, registry.Point{Hash: g[:]})
	if e != nil || got.Next != 1 || !got.Covered || !got.Assembled {
		t.Fatal(got, e)
	}
	ref.NaxaHeight++
	ref.NaxaBlockId = bytes.Repeat([]byte{2}, 32)
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	again, e := d.stepV2(ctx, ref, registry.Point{Hash: g[:]})
	if e != nil || again.Next != 1 || !again.Covered || !again.Assembled {
		t.Fatal(again, e)
	}
	if driverRef := d.v2Cache.Ref(); driverRef.Height != 2 {
		t.Fatal("cache locator not refreshed", driverRef.Height)
	}
	newer, _ := registry.RefFromWire(ref)
	a := observerStoreConfig(validConfig(), registry.PageFromV2(newer))
	if a.Domain != cfg.Domain {
		t.Fatal("locator changed stable storage domain")
	}
	newer.Manifest.ControlDigest = bytes.Repeat([]byte{9}, 32)
	a = observerStoreConfig(validConfig(), registry.PageFromV2(newer))
	if a.Domain != cfg.Domain {
		t.Fatal("mutable controls changed stable storage domain")
	}
}
