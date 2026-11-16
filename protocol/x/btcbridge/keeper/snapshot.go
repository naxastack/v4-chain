package keeper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	sdk "github.com/cosmos/cosmos-sdk/types"
	query "github.com/cosmos/cosmos-sdk/types/query"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var registrySealKey = []byte{3}

type registrySeal struct {
	Chain  string
	Height int64
	Hash   []byte
}

// SealRegistryBlock records the real ABCI block ID for later SDK historical
// queries, whose reconstructed context does not contain a reliable HeaderHash.
// It is not exported as genesis history or a Bitcoin finality proof.
func (k Keeper) SealRegistryBlock(ctx sdk.Context) error {
	cfg, e := registry.Settings(newSDKStore(ctx, k.storeKey, true))
	if e != nil {
		return e
	}
	configured, e := registry.HasAddressPolicy(newSDKStore(ctx, k.storeKey, true))
	if e != nil {
		return e
	}
	if !cfg.Enabled && !configured {
		return nil
	}
	store := ctx.KVStore(k.storeKey)
	if ctx.BlockHeight() < 1 || len(ctx.HeaderHash()) != 32 || bytes.Equal(ctx.HeaderHash(), make([]byte, 32)) {
		store.Delete(registrySealKey)
		return nil
	}
	if cfg.ChainID != ctx.ChainID() {
		return types.ErrRegistryState
	}
	b, e := json.Marshal(registrySeal{ctx.ChainID(), ctx.BlockHeight(), ctx.HeaderHash()})
	if e != nil {
		return e
	}
	store.Set(registrySealKey, b)
	return nil
}
func snapshotError(e error) error { return status.Error(codes.FailedPrecondition, e.Error()) }
func (k Keeper) snapshotAt(ctx sdk.Context, want *types.RegistrySnapshotRef) (registry.Snapshot, types.RegistrySnapshotRef, error) {
	var seal registrySeal
	var ref types.RegistrySnapshotRef
	b := ctx.KVStore(k.storeKey).Get(registrySealKey)
	// SDK CreateQueryContext loads the correct historical KV version but resets
	// its header height to checkState's latest header. On query contexts trust
	// the seal inside the selected KV version, never that reconstructed header.
	if len(b) == 0 || len(b) > 512 || json.Unmarshal(b, &seal) != nil || seal.Chain != ctx.ChainID() || seal.Height < 1 || (!ctx.IsCheckTx() && seal.Height != ctx.BlockHeight()) || len(seal.Hash) != 32 || bytes.Equal(seal.Hash, make([]byte, 32)) {
		return registry.Snapshot{}, ref, snapshotError(registry.ErrSnapshot)
	}
	x, e := registry.Capture(newSDKStore(ctx, k.storeKey, true))
	if e != nil {
		if errors.Is(e, registry.ErrState) || errors.Is(e, registry.ErrGap) {
			return x, ref, snapshotError(fmt.Errorf("%w: %w", registry.ErrSnapshot, registry.ErrGap))
		}
		return x, ref, snapshotError(fmt.Errorf("%w: %v", registry.ErrSnapshot, e))
	}
	if x.Config.ChainID != ctx.ChainID() {
		return x, ref, snapshotError(registry.ErrSnapshot)
	}
	controlDigest, e := types.ControlScriptDigest(x.Config.Genesis, x.Config.ControlScripts)
	if e != nil {
		return x, ref, snapshotError(e)
	}
	ref = types.RegistrySnapshotRef{NaxaChainId: ctx.ChainID(), Network: x.Config.Network, BitcoinGenesis: x.Config.Genesis, NaxaHeight: uint64(seal.Height), NaxaBlockId: seal.Hash, RegistryVersion: x.Version, SnapshotDigest: x.Digest, ControlScriptDigest: controlDigest}
	if want != nil && !proto.Equal(want, &ref) {
		return x, ref, snapshotError(registry.ErrSnapshot)
	}
	return x, ref, nil
}
func (k Keeper) snapshotPage(ctx sdk.Context, want *types.RegistrySnapshotRef, p *query.PageRequest, purpose string, after, to uint64) (registry.Snapshot, types.RegistrySnapshotRef, registry.Page, error) {
	if p == nil {
		p = &query.PageRequest{}
	}
	if p.Offset != 0 || p.Reverse || p.CountTotal || p.Limit > 50 || len(p.Key) > 1024 || len(p.Key) > 0 && want == nil {
		return registry.Snapshot{}, types.RegistrySnapshotRef{}, registry.Page{}, status.Error(codes.InvalidArgument, registry.ErrSnapshot.Error())
	}
	x, ref, e := k.snapshotAt(ctx, want)
	if e != nil {
		return x, ref, registry.Page{}, e
	}
	if to == 0 {
		to = ref.RegistryVersion
	}
	domain, _ := proto.Marshal(&ref)
	page, e := x.Page(purpose, domain, after, to, p.Limit, p.Key)
	if e != nil {
		return x, ref, page, snapshotError(e)
	}
	return x, ref, page, nil
}
func (k Keeper) pageViews(ctx sdk.Context, p registry.Page, version uint64) ([]types.DepositAddressView, error) {
	out := make([]types.DepositAddressView, 0, len(p.Records))
	for i := range p.Records {
		v, e := k.registryView(ctx, registry.Result{Record: &p.Records[i], Version: version})
		if e != nil {
			return nil, snapshotError(e)
		}
		out = append(out, v)
	}
	return out, nil
}
func (q queryServer) RegistrySnapshot(goCtx context.Context, req *types.QueryRegistrySnapshotRequest) (*types.QueryRegistrySnapshotResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "nil snapshot request")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	x, ref, p, e := q.snapshotPage(ctx, req.Snapshot, req.Pagination, "snapshot", 0, 0)
	if e != nil {
		return nil, e
	}
	views, e := q.pageViews(ctx, p, ref.RegistryVersion)
	if e != nil {
		return nil, e
	}
	s, e := q.Status(ctx, &types.QueryStatusRequest{})
	if e != nil {
		return nil, e
	}
	cfg, e := q.ModuleParams(ctx)
	if e != nil {
		return nil, snapshotError(e)
	}
	return &types.QueryRegistrySnapshotResponse{Snapshot: ref, Addresses: views, ControlScripts: x.Config.ControlScripts, ScanAnchor: types.HeaderTip{Height: x.Config.ScanAnchor.Height, Hash: x.Config.ScanAnchor.Hash}, AcceptedTip: s.Tip, HeadReady: s.Ready && cfg.Enabled, Pagination: &query.PageResponse{NextKey: p.Next, Total: p.Total}}, nil
}
func (q queryServer) RegistryChanges(goCtx context.Context, req *types.QueryRegistryChangesRequest) (*types.QueryRegistryChangesResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "nil changes request")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	_, ref, p, e := q.snapshotPage(ctx, req.Snapshot, req.Pagination, "changes", req.AfterVersion, req.ToVersion)
	if e != nil {
		return nil, e
	}
	views, e := q.pageViews(ctx, p, ref.RegistryVersion)
	if e != nil {
		return nil, e
	}
	return &types.QueryRegistryChangesResponse{Snapshot: ref, Addresses: views, AfterVersion: req.AfterVersion, ToVersion: ref.RegistryVersion, Pagination: &query.PageResponse{NextKey: p.Next, Total: p.Total}}, nil
}
func (q queryServer) lookupSnapshot(ctx sdk.Context, req *types.QueryLookupScriptRequest) (*types.QueryLookupScriptResponse, error) {
	x, ref, e := q.snapshotAt(ctx, req.Snapshot)
	if e != nil {
		return nil, e
	}
	r, e := x.Lookup(req.Script)
	if e != nil {
		return nil, status.Error(codes.InvalidArgument, e.Error())
	}
	view, e := q.registryView(ctx, r)
	if e != nil {
		return nil, snapshotError(e)
	}
	if r.Record == nil {
		view.Status = "NotRegistered"
	}
	return &types.QueryLookupScriptResponse{Address: view, Snapshot: &ref}, nil
}
