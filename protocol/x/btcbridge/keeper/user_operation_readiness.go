package keeper

import (
	"context"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// UserOperationReadiness never allocates addresses, changes state or executes messages.
func (q queryServer) UserOperationReadiness(goCtx context.Context, req *types.QueryUserOperationReadinessRequest) (*types.QueryUserOperationReadinessResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request required")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	out := &types.QueryUserOperationReadinessResponse{ChainId: ctx.ChainID(), Height: ctx.BlockHeight(), MinimumDepositSat: uint64(minimumDepositSat)}
	if e := q.CheckRedemptionFence(ctx); e != nil {
		out.RedemptionFenceReason = e.Error()
	} else {
		out.RedemptionFenceReady = true
	}
	p, _, e := registry.AddressSettings(newSDKStore(ctx, q.storeKey, true))
	if e != nil {
		out.AddressRootReason = e.Error()
		return out, nil
	}
	if !p.Enabled {
		out.AddressRootReason = "address policy disabled"
		return out, nil
	}
	root, e := q.LoadActiveAddressRoot(ctx, p.Root.WalletID, p.Root.RootID)
	if e == nil {
		e = registry.CheckAddressAllocation(newSDKStore(ctx, q.storeKey, true), root)
	}
	if e != nil {
		out.AddressRootReason = e.Error()
	} else {
		out.AddressRootReady = true
	}
	return out, nil
}
