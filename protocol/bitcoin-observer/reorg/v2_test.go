package reorg

import (
	"bytes"
	"context"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/backfill"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/certification"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
	"testing"
)

func TestV2RecoveryRewindsBothWatermarksAndKeepsOriginalRegistryProvenance(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	g := chaincfg.RegressionNetParams.GenesisHash
	wallet := bytes.Repeat([]byte{7}, 32)
	m := core.RegistryManifestV2{Format: 2, ChainID: "naxa-test", Network: "regtest", Genesis: g[:], RootBindingDigest: bytes.Repeat([]byte{1}, 32), PolicyVersion: 1}
	m, e := core.InitialPublicManifest(m, wallet, 1)
	if e != nil {
		t.Fatal(e)
	}
	old := f.old.BlockHash()
	ref := rw.RegistrySnapshotRefV2{State: rw.StateFromCore(m, wallet, 1), NaxaHeight: 3, NaxaBlockId: bytes.Repeat([]byte{4}, 32), ScanAnchor: rw.RegistryHeaderV2{Hash: g[:]}, AcceptedTip: rw.RegistryHeaderV2{Height: 2, Hash: old[:]}, DigestAlgorithm: rw.DigestAlgorithmV2}
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	index, _ := registry.NewRegistryDB(f.db, func(b []byte) (string, error) { return string(b), nil })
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
	back := backfill.Worker{DB: f.db, History: f.h, Chain: "naxa-test", RegistryReader: pin}
	proof := certification.V2Worker{DB: f.db, History: f.h, Reader: pin, Chain: "naxa-test", Account: "observer"}
	for i := 0; i < 3; i++ {
		if _, e = back.Step(ctx); e != nil {
			t.Fatal(e)
		}
		if _, e = proof.Step(ctx); e != nil {
			t.Fatal(e)
		}
	}
	ref.NaxaHeight = 4
	ref.NaxaBlockId = bytes.Repeat([]byte{5}, 32)
	ref.AcceptedTip.Hash = f.page.Tip.Hash
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	if _, e = index.BeginInstall(ctx, ref, pin); e != nil {
		t.Fatal(e)
	}
	if e = index.Activate(ctx, id); e != nil {
		t.Fatal(e)
	}
	coordinator := Coordinator{DB: f.db, Source: f.s, Chain: "naxa-test", Account: "observer", MaxDepth: 4}
	result, e := coordinator.Recover(ctx, f.page.Tip)
	if e != nil || !result.Changed || result.Next != 2 {
		t.Fatal(result, e)
	}
	if _, e = f.h.Extend(ctx, f.s); e != nil {
		t.Fatal(e)
	}
	back.Target = &f.page.Tip
	proof.Target = &f.page.Tip
	progress, e := back.Step(ctx)
	if e != nil || !progress.Done || progress.NextHeight != 3 {
		t.Fatal(progress, e)
	}
	assembled, e := proof.Step(ctx)
	if e != nil || !assembled.Done || assembled.NextHeight != 3 {
		t.Fatal(assembled, e)
	}
	page := registry.PageFromV2(pin.Ref())
	page.Tip = f.page.Tip
	fact, e := backfill.ReadFact(f.db, page, 2)
	if e != nil || fact.Hash != f.alternate.BlockHash() || fact.RegistryV2 == nil || fact.RegistryV2.Height != 3 || !bytes.Equal(fact.RegistryV2.Tip.Hash, old[:]) {
		t.Fatal("recovery relabelled original registry reference", fact, e)
	}
}
