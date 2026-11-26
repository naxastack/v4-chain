package keeper_test

import (
	"math"
	"math/big"
	"testing"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/dydxprotocol/v4-chain/protocol/lib"
	authtest "github.com/dydxprotocol/v4-chain/protocol/testutil/auth"
	banktest "github.com/dydxprotocol/v4-chain/protocol/testutil/bank"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	keepertest "github.com/dydxprotocol/v4-chain/protocol/testutil/keeper"
	sampletest "github.com/dydxprotocol/v4-chain/protocol/testutil/sample"
	testutil "github.com/dydxprotocol/v4-chain/protocol/testutil/util"
	assettypes "github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"github.com/stretchr/testify/require"
)

func TestCollateralPoolAssetQuantumsMatchesBankBalances(t *testing.T) {
	ctx, k, pricesKeeper, perpetualsKeeper, accountKeeper, bankKeeper, assetsKeeper, _, _, _, _ :=
		keepertest.SubaccountsKeepers(t, true)
	require.NoError(t, keepertest.CreateUsdcAsset(ctx, assetsKeeper))
	keepertest.CreateTestMarkets(t, ctx, pricesKeeper)
	keepertest.CreateTestLiquidityTiers(t, ctx, perpetualsKeeper)
	keepertest.CreateTestPerpetuals(t, ctx, perpetualsKeeper)
	authtest.CreateTestModuleAccount(ctx, accountKeeper, types.ModuleName, []string{})

	owner := sampletest.AccAddress()
	spotID := types.SubaccountId{Owner: owner, Number: 2}
	isolatedID := types.SubaccountId{Owner: owner, Number: 3}
	setTransferTestSubaccount(k, ctx, spotID, types.AccountType_ACCOUNT_TYPE_SPOT, 500)
	k.SetSubaccount(ctx, types.Subaccount{
		Id:                 &isolatedID,
		AccountType:        types.AccountType_ACCOUNT_TYPE_PERPETUAL,
		AssetPositions:     testutil.CreateUsdcAssetPositions(big.NewInt(700)),
		PerpetualPositions: []*types.PerpetualPosition{&constants.PerpetualPosition_OneISOLong},
	})

	isolatedPool := authtypes.NewModuleAddress(
		types.ModuleName + ":" + lib.UintToString(constants.PerpetualPosition_OneISOLong.PerpetualId),
	)
	require.NoError(t, banktest.FundAccount(
		ctx,
		types.ModuleAddress,
		sdk.NewCoins(sdk.NewCoin(constants.Usdc.Denom, sdkmath.NewInt(500))),
		*bankKeeper,
	))
	require.NoError(t, banktest.FundAccount(
		ctx,
		isolatedPool,
		sdk.NewCoins(sdk.NewCoin(constants.Usdc.Denom, sdkmath.NewInt(700))),
		*bankKeeper,
	))

	balances, err := k.GetCollateralPoolAssetQuantums(ctx, assettypes.AssetUsdc.Id)
	require.NoError(t, err)
	require.Equal(t, int64(500), balances[types.ModuleAddress.String()].Int64())
	require.Equal(t, int64(700), balances[isolatedPool.String()].Int64())
	require.Equal(
		t,
		bankKeeper.GetBalance(ctx, types.ModuleAddress, constants.Usdc.Denom).Amount.BigInt(),
		balances[types.ModuleAddress.String()],
	)
	require.Equal(
		t,
		bankKeeper.GetBalance(ctx, isolatedPool, constants.Usdc.Denom).Amount.BigInt(),
		balances[isolatedPool.String()],
	)
}

func TestBankToPerpetualInsufficientFundsLeavesStateUnchanged(t *testing.T) {
	ctx, k, pricesKeeper, perpetualsKeeper, accountKeeper, bankKeeper, assetsKeeper, _, _, _, _ :=
		keepertest.SubaccountsKeepers(t, true)
	require.NoError(t, keepertest.CreateUsdcAsset(ctx, assetsKeeper))
	require.NoError(t, assetsKeeper.CreateAssetPolicy(ctx, assettypes.AssetPolicyUsdc))
	keepertest.CreateTestMarkets(t, ctx, pricesKeeper)
	keepertest.CreateTestLiquidityTiers(t, ctx, perpetualsKeeper)
	keepertest.CreateTestPerpetuals(t, ctx, perpetualsKeeper)
	authtest.CreateTestModuleAccount(ctx, accountKeeper, types.ModuleName, []string{})

	owner := sampletest.AccAddress()
	ownerAddress := sdk.MustAccAddressFromBech32(owner)
	perpetualID := types.SubaccountId{Owner: owner, Number: 2}
	k.SetSubaccount(ctx, types.Subaccount{
		Id:                 &perpetualID,
		AccountType:        types.AccountType_ACCOUNT_TYPE_PERPETUAL,
		AssetPositions:     testutil.CreateUsdcAssetPositions(big.NewInt(600)),
		PerpetualPositions: []*types.PerpetualPosition{&constants.PerpetualPosition_OneISOLong},
	})

	isolatedPool := authtypes.NewModuleAddress(
		types.ModuleName + ":" + lib.UintToString(constants.PerpetualPosition_OneISOLong.PerpetualId),
	)
	require.NoError(t, banktest.FundAccount(
		ctx,
		ownerAddress,
		sdk.NewCoins(sdk.NewCoin(constants.Usdc.Denom, sdkmath.NewInt(100))),
		*bankKeeper,
	))
	require.NoError(t, banktest.FundAccount(
		ctx,
		isolatedPool,
		sdk.NewCoins(sdk.NewCoin(constants.Usdc.Denom, sdkmath.NewInt(600))),
		*bankKeeper,
	))
	eventsBefore := len(ctx.EventManager().Events())

	err := k.DepositFundsFromBankToSubaccount(
		ctx,
		ownerAddress,
		perpetualID,
		assettypes.AssetUsdc.Id,
		big.NewInt(500),
	)
	require.ErrorIs(t, err, sdkerrors.ErrInsufficientFunds)
	require.Equal(t, int64(600), getTransferTestUsdcBalance(k, ctx, perpetualID))
	require.Equal(t, int64(100), bankKeeper.GetBalance(ctx, ownerAddress, constants.Usdc.Denom).Amount.Int64())
	require.Equal(t, int64(600), bankKeeper.GetBalance(ctx, isolatedPool, constants.Usdc.Denom).Amount.Int64())
	require.Len(t, ctx.EventManager().Events(), eventsBefore)
	require.Empty(t, keepertest.GetSubaccountUpdateEventsFromIndexerBlock(ctx, k))
}

func TestSpotWithdrawEpochOverflowRollsBackStateAndEvents(t *testing.T) {
	ctx, k, _, _, _, bankKeeper, assetsKeeper, _, _, _, _ :=
		keepertest.SubaccountsKeepers(t, true)
	require.NoError(t, keepertest.CreateUsdcAsset(ctx, assetsKeeper))
	require.NoError(t, assetsKeeper.CreateAssetPolicy(ctx, assettypes.AssetPolicyUsdc))

	owner := sampletest.AccAddress()
	ownerAddress := sdk.MustAccAddressFromBech32(owner)
	spotID := types.SubaccountId{Owner: owner, Number: 1}
	setTransferTestSubaccount(k, ctx, spotID, types.AccountType_ACCOUNT_TYPE_SPOT, 100)
	k.SetTypedSubaccount(ctx, owner, types.AccountType_ACCOUNT_TYPE_SPOT, spotID)
	k.SetSpotOrderEpoch(ctx, spotID, assettypes.AssetUsdc.Id, math.MaxUint64)
	require.NoError(t, banktest.FundAccount(
		ctx,
		types.ModuleAddress,
		sdk.NewCoins(sdk.NewCoin(constants.Usdc.Denom, sdkmath.NewInt(100))),
		*bankKeeper,
	))
	eventsBefore := len(ctx.EventManager().Events())

	err := k.WithdrawFundsFromSubaccountToBank(
		ctx,
		spotID,
		ownerAddress,
		assettypes.AssetUsdc.Id,
		big.NewInt(40),
	)
	require.ErrorIs(t, err, types.ErrSpotOrderEpochOverflow)
	require.Equal(t, int64(100), getTransferTestUsdcBalance(k, ctx, spotID))
	require.Equal(
		t,
		int64(100),
		bankKeeper.GetBalance(ctx, types.ModuleAddress, constants.Usdc.Denom).Amount.Int64(),
	)
	require.Equal(t, uint64(math.MaxUint64), k.GetSpotOrderEpoch(ctx, spotID, assettypes.AssetUsdc.Id))
	require.Len(t, ctx.EventManager().Events(), eventsBefore)
	require.Empty(t, keepertest.GetSubaccountUpdateEventsFromIndexerBlock(ctx, k))
}

func TestBankDepositAuthorizationFailureDoesNotMutateState(t *testing.T) {
	ctx, k, _, _, _, bankKeeper, assetsKeeper, _, _, _, _ :=
		keepertest.SubaccountsKeepers(t, true)
	require.NoError(t, keepertest.CreateUsdcAsset(ctx, assetsKeeper))
	require.NoError(t, assetsKeeper.CreateAssetPolicy(ctx, assettypes.AssetPolicyUsdc))

	owner := sampletest.AccAddress()
	otherAddress := sdk.MustAccAddressFromBech32(sampletest.AccAddress())
	spotID := types.SubaccountId{Owner: owner, Number: 1}
	setTransferTestSubaccount(k, ctx, spotID, types.AccountType_ACCOUNT_TYPE_SPOT, 0)
	k.SetTypedSubaccount(ctx, owner, types.AccountType_ACCOUNT_TYPE_SPOT, spotID)
	require.NoError(t, banktest.FundAccount(
		ctx,
		otherAddress,
		sdk.NewCoins(sdk.NewCoin(constants.Usdc.Denom, sdkmath.NewInt(100))),
		*bankKeeper,
	))
	eventsBefore := len(ctx.EventManager().Events())

	err := k.DepositFundsFromBankToSubaccount(
		ctx,
		otherAddress,
		spotID,
		assettypes.AssetUsdc.Id,
		big.NewInt(50),
	)
	require.ErrorIs(t, err, types.ErrDepositOwnerMismatch)
	require.Zero(t, getTransferTestUsdcBalance(k, ctx, spotID))
	require.Equal(
		t,
		int64(100),
		bankKeeper.GetBalance(ctx, otherAddress, constants.Usdc.Denom).Amount.Int64(),
	)
	require.Zero(t, bankKeeper.GetBalance(ctx, types.ModuleAddress, constants.Usdc.Denom).Amount.Int64())
	require.Len(t, ctx.EventManager().Events(), eventsBefore)
	require.Empty(t, keepertest.GetSubaccountUpdateEventsFromIndexerBlock(ctx, k))
}
