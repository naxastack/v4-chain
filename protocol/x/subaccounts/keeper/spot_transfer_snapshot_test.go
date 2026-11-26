package keeper_test

import (
	"math"
	"math/big"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/gogoproto/proto"
	spot "github.com/dydxprotocol/v4-chain/protocol/indexer/spot/v1"
	banktest "github.com/dydxprotocol/v4-chain/protocol/testutil/bank"
	keepertest "github.com/dydxprotocol/v4-chain/protocol/testutil/keeper"
	sampletest "github.com/dydxprotocol/v4-chain/protocol/testutil/sample"
	assettypes "github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"github.com/stretchr/testify/require"

	sdkmath "cosmossdk.io/math"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
)

func TestSpotWithdrawBalanceSnapshotMatchesFinalEpoch(t *testing.T) {
	for _, amount := range []int64{25, 100} {
		t.Run(big.NewInt(amount).String(), func(t *testing.T) {
			ctx, k, _, _, _, bankKeeper, assets, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
			require.NoError(t, keepertest.CreateUsdcAsset(ctx, assets))
			require.NoError(t, assets.CreateAssetPolicy(ctx, assettypes.AssetPolicyUsdc))
			owner := sampletest.AccAddress()
			ownerAddress := sdk.MustAccAddressFromBech32(owner)
			sender := types.SubaccountId{Owner: owner, Number: 1}
			setTransferTestSubaccount(k, ctx, sender, types.AccountType_ACCOUNT_TYPE_SPOT, 100)
			k.SetTypedSubaccount(ctx, owner, types.AccountType_ACCOUNT_TYPE_SPOT, sender)
			k.SetSpotOrderEpoch(ctx, sender, 0, 1)
			require.NoError(t, banktest.FundAccount(
				ctx,
				types.ModuleAddress,
				sdk.NewCoins(sdk.NewCoin(constants.Usdc.Denom, sdkmath.NewInt(100))),
				*bankKeeper,
			))
			manager := k.GetIndexerEventManager()
			manager.ClearEvents(ctx)
			child, commit := ctx.CacheContext()
			require.NoError(t, k.WithdrawFundsFromSubaccountToBank(child, sender, ownerAddress, 0, big.NewInt(amount)))
			require.Equal(t, uint64(2), k.GetSpotOrderEpoch(child, sender, 0))
			require.Equal(t, int64(100)-amount, getTransferTestUsdcBalance(k, child, sender))
			require.Empty(t, manager.ProduceBlock(ctx).Events, "uncommitted transfer must not publish events")
			require.Equal(t, int64(100), getTransferTestUsdcBalance(k, ctx, sender))
			require.Equal(t, uint64(1), k.GetSpotOrderEpoch(ctx, sender, 0))
			var last *spot.BusinessBalanceEventV1
			for _, event := range manager.ProduceBlock(child).Events {
				if event.Subtype != "spot_balance" {
					continue
				}
				var balance spot.BusinessBalanceEventV1
				require.NoError(t, proto.Unmarshal(event.DataBytes, &balance))
				if balance.Account.Owner == sender.Owner && balance.Account.Number == sender.Number && balance.AssetId == 0 {
					last = &balance
				}
			}
			require.NotNil(t, last)
			require.Equal(t, big.NewInt(100-amount).String(), last.TotalQuantums)
			require.Equal(t, "0", last.StatefulReservedQuantums)
			require.Equal(t, k.GetSpotOrderEpoch(child, sender, 0), last.OrderEpoch, "last replayable balance snapshot must carry the final epoch, including zero positions")
			commit()
			require.Equal(t, uint64(2), k.GetSpotOrderEpoch(ctx, sender, 0))
			require.NotEmpty(t, manager.ProduceBlock(ctx).Events)
		})
	}
}

func TestSpotWithdrawBalanceSnapshotFailureIsAtomic(t *testing.T) {
	for _, tc := range []struct {
		name   string
		epoch  uint64
		amount int64
	}{
		{"insufficient", 1, 101}, {"epoch_overflow", math.MaxUint64, 25},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, k, _, _, _, bankKeeper, assets, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
			require.NoError(t, keepertest.CreateUsdcAsset(ctx, assets))
			require.NoError(t, assets.CreateAssetPolicy(ctx, assettypes.AssetPolicyUsdc))
			owner := sampletest.AccAddress()
			ownerAddress := sdk.MustAccAddressFromBech32(owner)
			sender := types.SubaccountId{Owner: owner, Number: 1}
			setTransferTestSubaccount(k, ctx, sender, types.AccountType_ACCOUNT_TYPE_SPOT, 100)
			k.SetTypedSubaccount(ctx, owner, types.AccountType_ACCOUNT_TYPE_SPOT, sender)
			k.SetSpotOrderEpoch(ctx, sender, 0, tc.epoch)
			require.NoError(t, banktest.FundAccount(
				ctx,
				types.ModuleAddress,
				sdk.NewCoins(sdk.NewCoin(constants.Usdc.Denom, sdkmath.NewInt(100))),
				*bankKeeper,
			))
			manager := k.GetIndexerEventManager()
			manager.ClearEvents(ctx)
			require.Error(t, k.WithdrawFundsFromSubaccountToBank(ctx, sender, ownerAddress, 0, big.NewInt(tc.amount)))
			require.Equal(t, tc.epoch, k.GetSpotOrderEpoch(ctx, sender, 0))
			require.Equal(t, int64(100), getTransferTestUsdcBalance(k, ctx, sender))
			require.Empty(t, manager.ProduceBlock(ctx).Events)
		})
	}
}
