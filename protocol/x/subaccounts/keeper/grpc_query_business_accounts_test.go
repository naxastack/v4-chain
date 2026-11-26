package keeper_test

import (
	"github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	keepertest "github.com/dydxprotocol/v4-chain/protocol/testutil/keeper"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"testing"
)

func TestBusinessAccountsQuery(t *testing.T) {
	ctx, k, _, _, _, _, _, _, _, _, _ := keepertest.SubaccountsKeepers(t, false)
	owner := constants.AliceAccAddress.String()
	r, err := k.BusinessAccounts(ctx, &types.QueryBusinessAccountsRequest{Owner: owner})
	require.NoError(t, err)
	require.False(t, r.Spot.Found)
	k.SetNextBusinessSubaccountNumber(ctx, owner, 7)
	id, err := k.AllocateBusinessSubaccount(ctx, owner, types.AccountType_ACCOUNT_TYPE_SPOT)
	require.NoError(t, err)
	k.SetSubaccount(ctx, types.Subaccount{Id: &id, AccountType: types.AccountType_ACCOUNT_TYPE_SPOT})
	r, err = k.BusinessAccounts(ctx, &types.QueryBusinessAccountsRequest{Owner: owner})
	require.NoError(t, err)
	require.True(t, r.Spot.Found)
	require.Equal(t, id, *r.Spot.Id)
	require.Equal(t, uint32(7), r.Spot.Id.Number)
	require.Equal(t, ctx.ChainID(), r.ChainId)
	require.Equal(t, uint64(ctx.BlockHeight()), r.Height)
	_, err = k.BusinessAccounts(ctx, nil)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = k.BusinessAccounts(ctx, &types.QueryBusinessAccountsRequest{Owner: "invalid"})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}
