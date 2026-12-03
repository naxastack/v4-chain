package keeper

import (
	"context"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/lib"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (k Keeper) BusinessAccounts(c context.Context, req *types.QueryBusinessAccountsRequest) (*types.QueryBusinessAccountsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "invalid request")
	}
	if _, err := sdk.AccAddressFromBech32(req.Owner); err != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid owner address")
	}
	ctx := lib.UnwrapSDKContext(c, types.ModuleName)
	if ctx.BlockHeight() < 0 {
		return nil, status.Error(codes.Internal, "invalid query height")
	}
	lookup := func(kind types.AccountType) (types.BusinessAccountLookup, error) {
		id, found, err := k.readTypedSubaccount(ctx, req.Owner, kind)
		if err != nil {
			return types.BusinessAccountLookup{}, status.Error(codes.FailedPrecondition, err.Error())
		}
		if !found {
			return types.BusinessAccountLookup{}, nil
		}
		account := k.GetSubaccount(ctx, id)
		if id.Owner != req.Owner || account.Id == nil || *account.Id != id || account.AccountType != kind {
			return types.BusinessAccountLookup{}, status.Error(codes.Internal, "inconsistent business account index")
		}
		return types.BusinessAccountLookup{Found: true, Id: &id}, nil
	}
	spot, err := lookup(types.AccountType_ACCOUNT_TYPE_SPOT)
	if err != nil {
		return nil, err
	}
	return &types.QueryBusinessAccountsResponse{ChainId: ctx.ChainID(), Height: uint64(ctx.BlockHeight()), Spot: spot}, nil
}
