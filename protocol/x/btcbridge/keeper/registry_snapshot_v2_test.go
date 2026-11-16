package keeper

import (
	"bytes"
	storetypes "cosmossdk.io/store/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	regwire "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

func TestRegistryV2PagesAreFixedToCommittedSeal(t *testing.T) {
	ctx, k, m := derivedAddressFixture(t)
	if _, e := k.ConfigureTSSAddressPolicy(ctx, m); e != nil {
		t.Fatal(e)
	}
	q := NewQueryServer(k)
	if _, e := q.RegistryManifestV2(ctx, &types.QueryRegistryManifestV2Request{}); e == nil {
		t.Fatal("unsealed state accepted")
	}
	if e := k.SealRegistryBlock(ctx); e != nil {
		t.Fatal(e)
	}
	empty, e := q.RegistryManifestV2(ctx, &types.QueryRegistryManifestV2Request{})
	if e != nil || empty.Snapshot.State.Revision != 0 {
		t.Fatal(empty, e)
	}
	for i := byte(4); i < 7; i++ {
		if _, e := NewMsgServerImpl(k).RequestDepositAddress(ctx, &types.MsgRequestDepositAddress{Sender: sdk.AccAddress(bytes.Repeat([]byte{i}, 20)).String(), Network: "regtest", RuleVersion: 1}); e != nil {
			t.Fatal(e)
		}
	}
	if e = k.SealRegistryBlock(ctx); e != nil {
		t.Fatal(e)
	}
	ms := ctx.MultiStore().(storetypes.CommitMultiStore)
	id := ms.Commit()
	historical, e := ms.CacheMultiStoreWithVersion(id.Version)
	if e != nil {
		t.Fatal(e)
	}
	old := ctx.WithMultiStore(historical).WithHeaderHash(nil)
	manifest, e := q.RegistryManifestV2(old, &types.QueryRegistryManifestV2Request{})
	if e != nil || manifest.Snapshot.State.ControlCount != 3 || regwire.ValidateSnapshot(manifest.Snapshot) != nil {
		t.Fatal(manifest, e)
	}
	first, e := q.RegistryRevisionsV2(old, &types.QueryRegistryRevisionsV2Request{Snapshot: &manifest.Snapshot, Limit: 1})
	if e != nil || len(first.Events) != 1 || first.NextRevision != 1 || first.Complete {
		t.Fatal(first, e)
	}
	seed, e := regwire.InitialState(manifest.Snapshot)
	if e != nil {
		t.Fatal(e)
	}
	event, e := first.Events[0].Core()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = registry.VerifyPublicRevision(seed, event); e != nil {
		t.Fatal("client could not verify H0", e)
	}
	if first.Events[0].Binding != nil || first.Events[0].Legacy != nil {
		t.Fatal("requested owner leaked")
	}
	newer := ctx.WithBlockHeight(2).WithHeaderHash(bytes.Repeat([]byte{8}, 32))
	if e = k.SealRegistryBlock(newer); e != nil {
		t.Fatal(e)
	}
	ms.Commit()
	pageReq := &types.QueryRegistryRevisionsV2Request{Snapshot: &manifest.Snapshot, AfterRevision: 1, Limit: 2}
	if _, e = q.RegistryRevisionsV2(newer, pageReq); e == nil {
		t.Fatal("mixed query versions accepted")
	}
	last, e := q.RegistryRevisionsV2(old.WithIsCheckTx(true).WithBlockHeight(999), pageReq)
	if e != nil || len(last.Events) != 2 || !last.Complete || last.NextRevision != 3 {
		t.Fatal(last, e)
	}
	bad := manifest.Snapshot
	bad.SnapshotDigest = bytes.Clone(bad.SnapshotDigest)
	bad.SnapshotDigest[0] ^= 1
	if _, e = q.RegistryRevisionsV2(old, &types.QueryRegistryRevisionsV2Request{Snapshot: &bad, Limit: 1}); e == nil {
		t.Fatal("forged ref accepted")
	}
	for _, r := range []*types.QueryRegistryRevisionsV2Request{{}, {Snapshot: &manifest.Snapshot, AfterRevision: 4}, {Snapshot: &manifest.Snapshot, Limit: 129}} {
		if _, e = q.RegistryRevisionsV2(old, r); e == nil {
			t.Fatal("bad cursor/budget accepted")
		}
	}
}
