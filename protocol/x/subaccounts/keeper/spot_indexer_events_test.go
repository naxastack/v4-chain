package keeper_test

import (
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/dtypes"
	spot "github.com/dydxprotocol/v4-chain/protocol/indexer/spot/v1"
	keepertest "github.com/dydxprotocol/v4-chain/protocol/testutil/keeper"
	sample "github.com/dydxprotocol/v4-chain/protocol/testutil/sample"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"github.com/stretchr/testify/require"
	"math/big"
	"testing"
)

func TestSpotBalanceEventUsesTransactionCache(t *testing.T) {
	ctx, k, _, _, _, _, _, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
	id := types.SubaccountId{Owner: sample.AccAddress(), Number: 1}
	k.SetSubaccount(ctx, types.Subaccount{Id: &id, AccountType: types.AccountType_ACCOUNT_TYPE_SPOT, AssetPositions: []*types.AssetPosition{{AssetId: 0, Quantums: dtypes.NewInt(100), StatefulReservedQuantums: dtypes.ZeroInt()}}})
	m := k.GetIndexerEventManager()
	m.ClearEvents(ctx)
	child, write := ctx.CacheContext()
	require.NoError(t, k.ReserveStatefulSpotQuantums(child, id, 0, big.NewInt(40)))
	find := func(childView bool) int {
		view := ctx
		if childView {
			view = child
		}
		n := 0
		for _, e := range m.ProduceBlock(view).Events {
			if e.Subtype != "spot_balance" {
				continue
			}
			n++
			var b spot.BusinessBalanceEventV1
			require.NoError(t, proto.Unmarshal(e.DataBytes, &b))
			require.Equal(t, "100", b.TotalQuantums)
			require.Equal(t, "40", b.StatefulReservedQuantums)
			require.Equal(t, uint64(1), b.OrderEpoch)
		}
		return n
	}
	require.Equal(t, 1, find(true))
	require.Zero(t, find(false), "discardable cache must not leak events")
	write()
	require.Equal(t, 1, find(false))
}

func TestSpotBalanceReleaseEventHasFinalReservation(t *testing.T) {
	ctx, k, _, _, _, _, _, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
	id := types.SubaccountId{Owner: sample.AccAddress(), Number: 1}
	k.SetSubaccount(ctx, types.Subaccount{Id: &id, AccountType: types.AccountType_ACCOUNT_TYPE_SPOT, AssetPositions: []*types.AssetPosition{{AssetId: 0, Quantums: dtypes.NewInt(100), StatefulReservedQuantums: dtypes.ZeroInt()}}})
	require.NoError(t, k.ReserveStatefulSpotQuantums(ctx, id, 0, big.NewInt(40)))
	m := k.GetIndexerEventManager()
	m.ClearEvents(ctx)
	require.NoError(t, k.ReleaseStatefulSpotQuantums(ctx, id, 0, big.NewInt(40)))
	var balances []spot.BusinessBalanceEventV1
	for _, e := range m.ProduceBlock(ctx).Events {
		if e.Subtype == "spot_balance" {
			var b spot.BusinessBalanceEventV1
			require.NoError(t, proto.Unmarshal(e.DataBytes, &b))
			balances = append(balances, b)
		}
	}
	require.Len(t, balances, 1)
	require.Equal(t, "100", balances[0].TotalQuantums)
	require.Equal(t, "0", balances[0].StatefulReservedQuantums)
	require.Equal(t, uint64(1), balances[0].OrderEpoch)
}

func TestBusinessAccountCreationEventCommitsWithMapping(t *testing.T) {
	ctx, k, _, _, _, _, _, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
	m := k.GetIndexerEventManager()
	m.ClearEvents(ctx)
	owner := sample.AccAddress()
	child, commit := ctx.CacheContext()
	id, e := k.AllocateBusinessSubaccount(child, owner, types.AccountType_ACCOUNT_TYPE_SPOT)
	require.NoError(t, e)
	k.SetSubaccount(child, types.Subaccount{Id: &id, AccountType: types.AccountType_ACCOUNT_TYPE_SPOT})
	var events []spot.BusinessAccountEventV1
	for _, e := range m.ProduceBlock(child).Events {
		if e.Subtype == "spot_account" {
			var v spot.BusinessAccountEventV1
			require.NoError(t, proto.Unmarshal(e.DataBytes, &v))
			events = append(events, v)
		}
	}
	require.Len(t, events, 1)
	require.Equal(t, owner, events[0].Account.Owner)
	require.Equal(t, id.Number, events[0].Account.Number)
	require.Equal(t, uint32(2), events[0].Account.AccountType)
	require.Equal(t, "created", events[0].Transition)
	_, e = k.AllocateBusinessSubaccount(child, owner, types.AccountType_ACCOUNT_TYPE_SPOT)
	require.Error(t, e)
	require.Empty(t, m.ProduceBlock(ctx).Events)
	commit()
	registered, exists := k.GetTypedSubaccount(ctx, owner, types.AccountType_ACCOUNT_TYPE_SPOT)
	require.True(t, exists)
	require.Equal(t, id, registered)
	require.Len(t, m.ProduceBlock(ctx).Events, 1)
}
