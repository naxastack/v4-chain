package keeper

import (
	"bytes"
	"context"
	"encoding/json"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/gogoproto/proto"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	regwire "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (k Keeper) registrySnapshotV2At(ctx sdk.Context, want *regwire.RegistrySnapshotRefV2) (regwire.RegistrySnapshotRefV2, error) {
	var seal registrySeal
	var out regwire.RegistrySnapshotRefV2
	raw := ctx.KVStore(k.storeKey).Get(registrySealKey)
	if len(raw) == 0 || len(raw) > 512 || json.Unmarshal(raw, &seal) != nil || seal.Chain != ctx.ChainID() || seal.Height < 1 || (!ctx.IsCheckTx() && seal.Height != ctx.BlockHeight()) || len(seal.Hash) != 32 || bytes.Equal(seal.Hash, make([]byte, 32)) {
		return out, snapshotError(core.ErrSnapshot)
	}
	m, e := core.CaptureManifestV2(newSDKStore(ctx, k.storeKey, true))
	if e != nil {
		return out, snapshotError(e)
	}
	if m.ChainID != ctx.ChainID() {
		return out, snapshotError(core.ErrSnapshot)
	}
	policy, _, e := core.AddressSettings(newSDKStore(ctx, k.storeKey, true))
	if e != nil {
		return out, e
	}
	header, e := k.Status(ctx)
	if e != nil {
		return out, snapshotError(e)
	}
	params, e := k.ModuleParams(ctx)
	if e != nil {
		return out, e
	}
	out = regwire.RegistrySnapshotRefV2{State: regwire.StateFromCore(m, policy.Root.WalletID, policy.GenerationRule), NaxaHeight: uint64(seal.Height), NaxaBlockId: seal.Hash, ScanAnchor: regwire.RegistryHeaderV2{Hash: m.Genesis}, AcceptedTip: regwire.RegistryHeaderV2{Hash: header.Tip.Hash[:], Height: uint32(header.Tip.Height), Revision: header.Tip.Revision, LastProgress: header.Tip.LastProgress}, DigestAlgorithm: regwire.DigestAlgorithmV2, HeadReady: params.Enabled && header.Ready}
	out.SnapshotDigest, e = regwire.SnapshotDigest(out)
	if e != nil {
		return out, e
	}
	if e = regwire.ValidateSnapshot(out); e != nil {
		return out, snapshotError(e)
	}
	if want != nil {
		if regwire.ValidateSnapshot(*want) != nil || !proto.Equal(want, &out) {
			return out, snapshotError(core.ErrSnapshot)
		}
	}
	return out, nil
}
func (q queryServer) RegistryManifestV2(goCtx context.Context, req *types.QueryRegistryManifestV2Request) (*types.QueryRegistryManifestV2Response, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "missing registry v2 query")
	}
	snapshot, e := q.registrySnapshotV2At(sdk.UnwrapSDKContext(goCtx), nil)
	if e != nil {
		return nil, e
	}
	return &types.QueryRegistryManifestV2Response{Snapshot: snapshot}, nil
}
func (q queryServer) RegistryRevisionsV2(goCtx context.Context, req *types.QueryRegistryRevisionsV2Request) (*types.QueryRegistryRevisionsV2Response, error) {
	if req == nil || req.Snapshot == nil || req.Limit > 128 || req.AfterRevision > req.Snapshot.State.Revision {
		return nil, status.Error(codes.InvalidArgument, "exact v2 reference and bounded revision cursor required")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	snapshot, e := q.registrySnapshotV2At(ctx, req.Snapshot)
	if e != nil {
		return nil, e
	}
	limit := req.Limit
	if limit == 0 {
		limit = 128
	}
	page, e := core.PagePublicRevisions(newSDKStore(ctx, q.storeKey, true), snapshot.State.Core(), req.AfterRevision, limit)
	if e != nil {
		return nil, snapshotError(e)
	}
	out := &types.QueryRegistryRevisionsV2Response{Snapshot: snapshot, NextRevision: req.AfterRevision}
	for _, event := range page.Events {
		previous := out.NextRevision
		out.Events = append(out.Events, regwire.RevisionFromCore(event))
		out.NextRevision = event.Revision
		out.Complete = out.NextRevision == snapshot.State.Revision
		if out.Size() > 256<<10 {
			out.Events = out.Events[:len(out.Events)-1]
			out.NextRevision = previous
			out.Complete = false
			break
		}
	}
	out.Complete = out.NextRevision == snapshot.State.Revision
	if len(out.Events) == 0 && !out.Complete {
		return nil, snapshotError(core.ErrCapacity)
	}
	return out, nil
}
