package keeper

import (
	"bytes"
	"strings"
	"testing"

	storetypes "cosmossdk.io/store/types"
	"github.com/btcsuite/btcd/chaincfg"
	sdk "github.com/cosmos/cosmos-sdk/types"
	query "github.com/cosmos/cosmos-sdk/types/query"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func TestRegistrySnapshotHistoricalPaging(t *testing.T) {
	ctx, k, c := registryFixture(t, 100)
	q := NewQueryServer(k)
	if _, e := q.RegistrySnapshot(ctx, &types.QueryRegistrySnapshotRequest{}); e == nil || !strings.Contains(e.Error(), "SnapshotUnavailable") {
		t.Fatal("unsealed state accepted", e)
	}
	for _, v := range c.Entries {
		r := requestAddress(t, ctx, k, v)
		if _, e := finalizeAddress(ctx, k, c, r.Address.RequestId, v); e != nil {
			t.Fatal(e)
		}
	}
	if e := k.SealRegistryBlock(ctx); e != nil {
		t.Fatal(e)
	}
	ms := ctx.MultiStore().(storetypes.CommitMultiStore)
	id := ms.Commit()
	historical, e := ms.CacheMultiStoreWithVersion(id.Version)
	if e != nil {
		t.Fatal(e)
	}
	old := ctx.WithMultiStore(historical).WithHeaderHash(nil)
	first, e := q.RegistrySnapshot(old, &types.QueryRegistrySnapshotRequest{Pagination: &query.PageRequest{Limit: 1}})
	if e != nil || len(first.Addresses) != 1 || first.Pagination.Total != 2 || len(first.Pagination.NextKey) == 0 || !bytes.Equal(first.Snapshot.NaxaBlockId, ctx.HeaderHash()) {
		t.Fatal(first, e)
	}
	// An empty new block changes S even when registry_version is unchanged.
	newer := ctx.WithBlockHeight(2).WithHeaderHash(bytes.Repeat([]byte{9}, 32))
	if e = k.SealRegistryBlock(newer); e != nil {
		t.Fatal(e)
	}
	ms.Commit()
	req := &types.QueryRegistrySnapshotRequest{Snapshot: &first.Snapshot, Pagination: &query.PageRequest{Limit: 1, Key: first.Pagination.NextKey}}
	if _, e = q.RegistrySnapshot(newer, req); e == nil {
		t.Fatal("mixed height accepted")
	}
	second, e := q.RegistrySnapshot(old, req)
	if e != nil || len(second.Addresses) != 1 || second.Addresses[0].RegistrationId != 2 || len(second.Pagination.NextKey) != 0 {
		t.Fatal(second, e)
	}
	lookup, e := q.LookupScript(old, &types.QueryLookupScriptRequest{Script: second.Addresses[0].Script, Snapshot: &first.Snapshot})
	if e != nil || lookup.Snapshot == nil || lookup.Address.RegistrationId != 2 {
		t.Fatal(lookup, e)
	}
	if _, e = q.LookupScript(newer, &types.QueryLookupScriptRequest{Script: second.Addresses[0].Script, Snapshot: &first.Snapshot}); e == nil {
		t.Fatal("lookup mixed views")
	}
	changes, e := q.RegistryChanges(old, &types.QueryRegistryChangesRequest{Snapshot: &first.Snapshot, AfterVersion: 1, ToVersion: 2, Pagination: &query.PageRequest{Limit: 1}})
	if e != nil || len(changes.Addresses) != 1 || changes.Pagination.Total != 1 {
		t.Fatal(changes, e)
	}
	if _, e = q.RegistryChanges(old, &types.QueryRegistryChangesRequest{AfterVersion: 3, ToVersion: 2}); e == nil || !strings.Contains(e.Error(), "RegistryGap") {
		t.Fatal(e)
	}
	for _, page := range []*query.PageRequest{{Offset: 1}, {Reverse: true}, {CountTotal: true}, {Limit: 51}, {Key: make([]byte, 1025)}} {
		if _, e = q.RegistrySnapshot(old, &types.QueryRegistrySnapshotRequest{Pagination: page}); e == nil {
			t.Fatal("unsupported page accepted")
		}
	}
	if _, e = q.RegistrySnapshot(old, &types.QueryRegistrySnapshotRequest{Pagination: &query.PageRequest{Limit: 1, Key: first.Pagination.NextKey}}); e == nil {
		t.Fatal("cursor without ref accepted")
	}
	if _, e = ms.CacheMultiStoreWithVersion(9999); e == nil {
		t.Fatal("missing version did not fail")
	}
	if e = ms.LoadVersion(2); e != nil {
		t.Fatal(e)
	}
	if _, e = q.RegistrySnapshot(newer.WithHeaderHash(nil), &types.QueryRegistrySnapshotRequest{}); e != nil {
		t.Fatal("reload lost seal", e)
	}
	exported, e := k.ExportModuleGenesis(newer)
	if e != nil {
		t.Fatal(e)
	}
	fresh, k2 := fixture(t)
	fresh = fresh.WithChainID(c.NaxaChainId).WithHeaderHash(bytes.Repeat([]byte{10}, 32))
	if e = k2.InitModuleGenesis(fresh, *exported); e != nil {
		t.Fatal(e)
	}
	if _, e = NewQueryServer(k2).RegistrySnapshot(fresh, &types.QueryRegistrySnapshotRequest{}); e == nil {
		t.Fatal("import fabricated old block seal")
	}
	if e = k2.SealRegistryBlock(fresh); e != nil {
		t.Fatal(e)
	}
	restored, e := NewQueryServer(k2).RegistrySnapshot(fresh, &types.QueryRegistrySnapshotRequest{})
	if e != nil || restored.Snapshot.RegistryVersion != 2 || bytes.Equal(restored.Snapshot.NaxaBlockId, first.Snapshot.NaxaBlockId) {
		t.Fatal(restored, e)
	}
	if e = ms.(interface{ PruneStores(int64) error }).PruneStores(1); e != nil {
		t.Fatal(e)
	}
	if _, e = ms.CacheMultiStoreWithVersion(1); e == nil {
		t.Fatal("pruned historical state fell back to latest")
	}
	if _, e = q.RegistrySnapshot(newer.WithHeaderHash(nil), &types.QueryRegistrySnapshotRequest{}); e != nil {
		t.Fatal("pruning removed latest state", e)
	}
}

func TestRegistrySnapshotCandidateAndMissingSeal(t *testing.T) {
	ctx, k, c := registryFixture(t, 100)
	requestAddress(t, ctx, k, c.Entries[0])
	k.SealRegistryBlock(ctx)
	q := NewQueryServer(k)
	r, e := q.RegistrySnapshot(ctx, &types.QueryRegistrySnapshotRequest{})
	if e != nil || len(r.Addresses) != 0 || len(r.ControlScripts) != 2 || r.IssuanceReady {
		t.Fatal(r, e)
	}
	before, e := k.ExportModuleGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = q.RegistrySnapshot(ctx.WithChainID("wrong-chain"), &types.QueryRegistrySnapshotRequest{}); e == nil {
		t.Fatal("wrong chain accepted")
	}
	k.SealRegistryBlock(ctx.WithHeaderHash(nil))
	if _, e = q.RegistrySnapshot(ctx, &types.QueryRegistrySnapshotRequest{}); e == nil {
		t.Fatal("missing block ID accepted")
	}
	after, e := k.ExportModuleGenesis(ctx)
	if e != nil || !bytes.Equal(before.Registry.Snapshot, after.Registry.Snapshot) {
		t.Fatal("query/seal changed registry", e)
	}
}

func TestRegistrySnapshotReorgAndBrokenInterval(t *testing.T) {
	ctx, k, c := registryFixture(t, 100)
	genesis := chaincfg.RegressionNetParams.GenesisBlock.Header
	a := mine(genesis, 71)
	if _, e := k.SubmitHeaders(ctx, [][]byte{raw(a)}); e != nil {
		t.Fatal(e)
	}
	r := requestAddress(t, ctx, k, c.Entries[0])
	if _, e := finalizeAddress(ctx, k, c, r.Address.RequestId, c.Entries[0]); e != nil {
		t.Fatal(e)
	}
	k.SealRegistryBlock(ctx)
	q := NewQueryServer(k)
	old, e := q.RegistrySnapshot(ctx, &types.QueryRegistrySnapshotRequest{})
	if e != nil {
		t.Fatal(e)
	}
	ctx = ctx.WithBlockHeight(2).WithHeaderHash(bytes.Repeat([]byte{2}, 32))
	fork := mine(genesis, 72)
	fork2 := mine(fork, 73)
	if _, e = k.SubmitHeaders(ctx, [][]byte{raw(fork), raw(fork2)}); e != nil {
		t.Fatal(e)
	}
	k.SealRegistryBlock(ctx)
	current, e := q.RegistrySnapshot(ctx, &types.QueryRegistrySnapshotRequest{})
	if e != nil || current.Addresses[0].Status != "Registered" || current.Snapshot.RegistryVersion != old.Snapshot.RegistryVersion || !bytes.Equal(current.Snapshot.SnapshotDigest, old.Snapshot.SnapshotDigest) {
		t.Fatal(current, e)
	}
	changes, e := q.RegistryChanges(ctx, &types.QueryRegistryChangesRequest{AfterVersion: 1, ToVersion: 1})
	if e != nil || len(changes.Addresses) != 0 {
		t.Fatal("changes are not a safety stream", e)
	}
	if _, e = q.RegistrySnapshot(ctx, &types.QueryRegistrySnapshotRequest{Snapshot: &old.Snapshot}); e == nil {
		t.Fatal("stale pre-reorg view accepted")
	}
	ctx.KVStore(k.storeKey).Delete([]byte("btc/registry/v1/request/00000000000000000001"))
	if _, e = q.RegistryChanges(ctx, &types.QueryRegistryChangesRequest{}); e == nil || !strings.Contains(e.Error(), "RegistryGap") {
		t.Fatal("broken interval silently skipped", e)
	}
}

func TestRegistrySnapshotRegistrationDuringPaging(t *testing.T) {
	_, _, c := registryFixture(t, 100)
	third := c.Entries[0]
	third.Recipient = sdk.AccAddress(bytes.Repeat([]byte{13}, 20)).String()
	third.Script = append([]byte{0, 20}, bytes.Repeat([]byte{3}, 20)...)
	third.DerivationReference = "path-third"
	third.GenerationReference = "proof-third"
	c.Entries = append(c.Entries, third)
	c.ControlScripts = append(c.ControlScripts, third.Script)
	ctx, k := fixture(t)
	ctx = ctx.WithChainID(c.NaxaChainId).WithHeaderHash(bytes.Repeat([]byte{1}, 32))
	genesis := types.DefaultGenesis()
	genesis.Params.Enabled = true
	genesis.Registry = &types.RegistryGenesis{Config: c}
	if e := k.InitModuleGenesis(ctx, *genesis); e != nil {
		t.Fatal(e)
	}
	for _, v := range c.Entries[:2] {
		r := requestAddress(t, ctx, k, v)
		if _, e := finalizeAddress(ctx, k, c, r.Address.RequestId, v); e != nil {
			t.Fatal(e)
		}
	}
	k.SealRegistryBlock(ctx)
	ms := ctx.MultiStore().(storetypes.CommitMultiStore)
	ms.Commit()
	oldStore, e := ms.CacheMultiStoreWithVersion(1)
	if e != nil {
		t.Fatal(e)
	}
	old := ctx.WithMultiStore(oldStore).WithHeaderHash(nil)
	q := NewQueryServer(k)
	first, e := q.RegistrySnapshot(old, &types.QueryRegistrySnapshotRequest{Pagination: &query.PageRequest{Limit: 1}})
	if e != nil {
		t.Fatal(e)
	}
	ctx = ctx.WithBlockHeight(2).WithHeaderHash(bytes.Repeat([]byte{2}, 32))
	r := requestAddress(t, ctx, k, third)
	if _, e = finalizeAddress(ctx, k, c, r.Address.RequestId, third); e != nil {
		t.Fatal(e)
	}
	k.SealRegistryBlock(ctx)
	ms.Commit()
	req := &types.QueryRegistrySnapshotRequest{Snapshot: &first.Snapshot, Pagination: &query.PageRequest{Limit: 1, Key: first.Pagination.NextKey}}
	if _, e = q.RegistrySnapshot(ctx, req); e == nil {
		t.Fatal("new registration mixed into old pages")
	}
	second, e := q.RegistrySnapshot(old, req)
	if e != nil || second.Pagination.Total != 2 || len(second.Addresses) != 1 || second.Snapshot.RegistryVersion != 2 {
		t.Fatal(second, e)
	}
	latest, e := q.RegistrySnapshot(ctx, &types.QueryRegistrySnapshotRequest{})
	if e != nil || latest.Snapshot.RegistryVersion != 3 || latest.Pagination.Total != 3 {
		t.Fatal(latest, e)
	}
	change, e := q.RegistryChanges(ctx, &types.QueryRegistryChangesRequest{AfterVersion: 2, ToVersion: 3})
	if e != nil || len(change.Addresses) != 1 || change.Addresses[0].Recipient != third.Recipient {
		t.Fatal(change, e)
	}
	absent, e := q.LookupScript(old, &types.QueryLookupScriptRequest{Script: third.Script, Snapshot: &first.Snapshot})
	if e != nil || absent.Address.Status != "NotRegistered" {
		t.Fatal("future binding leaked into history", absent, e)
	}
}
