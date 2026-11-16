package backfill

import (
	"bytes"
	"context"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
	"testing"
)

func TestV2BackfillUsesPinnedDBWithoutLegacyRefOrAddressImage(t *testing.T) {
	ctx := context.Background()
	db, h := setup(t, 100)
	g := chaincfg.RegressionNetParams.GenesisHash
	var raw bytes.Buffer
	chaincfg.RegressionNetParams.GenesisBlock.Serialize(&raw)
	if _, e := h.Append(1, 0, *g, raw.Bytes()); e != nil {
		t.Fatal(e)
	}
	wallet := bytes.Repeat([]byte{7}, 32)
	m := core.RegistryManifestV2{Format: 2, ChainID: "naxa-test", Network: "regtest", Genesis: g[:], RootBindingDigest: bytes.Repeat([]byte{1}, 32), PolicyVersion: 1}
	m, e := core.InitialPublicManifest(m, wallet, 1)
	if e != nil {
		t.Fatal(e)
	}
	ref := rw.RegistrySnapshotRefV2{State: rw.StateFromCore(m, wallet, 1), NaxaHeight: 1, NaxaBlockId: bytes.Repeat([]byte{1}, 32), ScanAnchor: rw.RegistryHeaderV2{Hash: g[:]}, AcceptedTip: rw.RegistryHeaderV2{Hash: g[:]}, DigestAlgorithm: rw.DigestAlgorithmV2}
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	index, e := registry.NewRegistryDB(db, func(b []byte) (string, error) { return string(b), nil })
	if e != nil {
		t.Fatal(e)
	}
	id, e := index.BeginInstall(ctx, ref, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = index.Activate(ctx, id); e != nil {
		t.Fatal(e)
	}
	pin, e := index.OpenActive(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer pin.Close()
	cache, e := registry.NewCachedReader(pin, 64, 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	defer cache.Close()
	w := Worker{DB: db, History: h, Chain: "naxa-test", RegistryReader: cache}
	first, e := w.Step(ctx)
	if e != nil || !first.Done || first.NextHeight != 1 {
		t.Fatal(first, e)
	}
	saved, e := registry.ReadSnapshot(db, "naxa-test")
	if e != nil || saved.Format != 2 || saved.Page.V2 == nil || saved.Page.Snapshot.ChainID != "" || len(saved.Page.Addresses) != 0 || len(saved.Page.Controls) != 0 {
		t.Fatal(saved, e)
	}
	fact, e := ReadFact(db, saved.Page, 0)
	if e != nil || fact.RegistryV2 == nil || fact.RegistryV2.Height != 1 || fact.Registry.ChainID != "" {
		t.Fatal(fact, e)
	}
	ref.NaxaHeight = 2
	ref.NaxaBlockId = bytes.Repeat([]byte{2}, 32)
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	if _, e = index.BeginInstall(ctx, ref, pin); e != nil {
		t.Fatal(e)
	}
	if e = index.Activate(ctx, id); e != nil {
		t.Fatal(e)
	}
	fresh := pin.Ref()
	fresh.Height = 2
	fresh.BlockID = ref.NaxaBlockId
	if e = cache.RefreshLocator(fresh); e != nil {
		t.Fatal(e)
	}
	again, e := w.Step(ctx)
	if e != nil || again.Snapshot != first.Snapshot || again.NextHeight != 1 {
		t.Fatal("locator refresh restarted scan", again, e)
	}
	var rev uint64
	db.View(func(v store.View) error { rev = v.Revision; return nil })
	if _, e = db.Update(rev, func(tx *store.Tx) error { return StageRewind(tx, registry.PageFromV2(fresh), 0) }); e != nil {
		t.Fatal(e)
	}
	rewound, e := w.Step(ctx)
	if e != nil || !rewound.Done || rewound.Snapshot != first.Snapshot {
		t.Fatal(rewound, e)
	}
}
