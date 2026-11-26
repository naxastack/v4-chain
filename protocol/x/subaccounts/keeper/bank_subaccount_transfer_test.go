package keeper_test

import (
	"math/big"
	"testing"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	banktest "github.com/dydxprotocol/v4-chain/protocol/testutil/bank"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	keepertest "github.com/dydxprotocol/v4-chain/protocol/testutil/keeper"
	sampletest "github.com/dydxprotocol/v4-chain/protocol/testutil/sample"
	assettypes "github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"github.com/stretchr/testify/require"
)

func TestBankSpotDepositAndWithdrawal(t *testing.T) {
	ctx, k, _, _, _, bankKeeper, assetsKeeper, _, _, _, _ :=
		keepertest.SubaccountsKeepers(t, true)
	require.NoError(t, keepertest.CreateUsdcAsset(ctx, assetsKeeper))
	require.NoError(t, assetsKeeper.CreateAssetPolicy(ctx, assettypes.AssetPolicyUsdc))

	owner := sampletest.AccAddress()
	ownerAddress := sdk.MustAccAddressFromBech32(owner)
	recipientAddress := sdk.MustAccAddressFromBech32(sampletest.AccAddress())
	require.NoError(t, banktest.FundAccount(
		ctx,
		ownerAddress,
		sdk.NewCoins(sdk.NewCoin(constants.Usdc.Denom, sdkmath.NewInt(1_000))),
		*bankKeeper,
	))

	spotID := types.SubaccountId{Owner: owner, Number: 1}
	k.SetSubaccount(ctx, types.Subaccount{
		Id:          &spotID,
		AccountType: types.AccountType_ACCOUNT_TYPE_SPOT,
	})
	k.SetTypedSubaccount(ctx, owner, types.AccountType_ACCOUNT_TYPE_SPOT, spotID)

	require.NoError(t, k.DepositFundsFromBankToSubaccount(
		ctx,
		ownerAddress,
		spotID,
		constants.Usdc.Id,
		big.NewInt(500),
	))
	spotSubaccount := k.GetSubaccount(ctx, spotID)
	require.Equal(t, int64(500), spotSubaccount.GetUsdcPosition().Int64())
	require.Equal(t, int64(500), bankKeeper.GetBalance(ctx, ownerAddress, constants.Usdc.Denom).Amount.Int64())
	require.Equal(t, int64(500), bankKeeper.GetBalance(ctx, types.ModuleAddress, constants.Usdc.Denom).Amount.Int64())

	epochBefore := k.GetSpotOrderEpoch(ctx, spotID, constants.Usdc.Id)
	require.NoError(t, k.WithdrawFundsFromSubaccountToBank(
		ctx,
		spotID,
		recipientAddress,
		constants.Usdc.Id,
		big.NewInt(200),
	))
	spotSubaccount = k.GetSubaccount(ctx, spotID)
	require.Equal(t, int64(300), spotSubaccount.GetUsdcPosition().Int64())
	require.Equal(t, int64(300), bankKeeper.GetBalance(ctx, types.ModuleAddress, constants.Usdc.Denom).Amount.Int64())
	require.Equal(t, int64(200), bankKeeper.GetBalance(ctx, recipientAddress, constants.Usdc.Denom).Amount.Int64())
	require.Equal(t, epochBefore+1, k.GetSpotOrderEpoch(ctx, spotID, constants.Usdc.Id))
}

func TestBankSpotDepositValidationAndRollback(t *testing.T) {
	ctx, k, _, _, _, bankKeeper, assetsKeeper, _, _, _, _ :=
		keepertest.SubaccountsKeepers(t, true)
	require.NoError(t, keepertest.CreateUsdcAsset(ctx, assetsKeeper))
	require.NoError(t, assetsKeeper.CreateAssetPolicy(ctx, assettypes.AssetPolicyUsdc))

	owner := sampletest.AccAddress()
	ownerAddress := sdk.MustAccAddressFromBech32(owner)
	require.NoError(t, banktest.FundAccount(
		ctx,
		ownerAddress,
		sdk.NewCoins(sdk.NewCoin(constants.Usdc.Denom, sdkmath.NewInt(100))),
		*bankKeeper,
	))
	spotID := types.SubaccountId{Owner: owner, Number: 1}

	err := k.DepositFundsFromBankToSubaccount(
		ctx,
		ownerAddress,
		spotID,
		constants.Usdc.Id,
		big.NewInt(10),
	)
	require.ErrorIs(t, err, types.ErrBankTransferSubaccountNotFound)

	k.SetSubaccount(ctx, types.Subaccount{Id: &spotID, AccountType: types.AccountType_ACCOUNT_TYPE_SPOT})
	k.SetTypedSubaccount(ctx, owner, types.AccountType_ACCOUNT_TYPE_SPOT, spotID)

	otherAddress := sdk.MustAccAddressFromBech32(sampletest.AccAddress())
	err = k.DepositFundsFromBankToSubaccount(
		ctx,
		otherAddress,
		spotID,
		constants.Usdc.Id,
		big.NewInt(10),
	)
	require.ErrorIs(t, err, types.ErrDepositOwnerMismatch)

	err = k.DepositFundsFromBankToSubaccount(
		ctx,
		ownerAddress,
		spotID,
		constants.Usdc.Id,
		big.NewInt(200),
	)
	require.Error(t, err)
	spotSubaccount := k.GetSubaccount(ctx, spotID)
	require.Zero(t, spotSubaccount.GetUsdcPosition().Sign())
	require.Equal(t, int64(100), bankKeeper.GetBalance(ctx, ownerAddress, constants.Usdc.Denom).Amount.Int64())
	require.Zero(t, bankKeeper.GetBalance(ctx, types.ModuleAddress, constants.Usdc.Denom).Amount.Int64())
}

func TestCreateInvalidBusinessAccountTypeRejected(t *testing.T) {
	require.ErrorIs(t,
		types.ValidateBusinessAccountType(types.AccountType_ACCOUNT_TYPE_PERPETUAL),
		types.ErrInvalidAccountType,
	)
	require.NoError(t, types.ValidateBusinessAccountType(types.AccountType_ACCOUNT_TYPE_SPOT))
}

func TestSpotWithdrawalAllowedWhenDepositsPaused(t *testing.T) {
	ctx, k, _, _, _, bankKeeper, assetsKeeper, _, _, _, _ :=
		keepertest.SubaccountsKeepers(t, true)
	require.NoError(t, keepertest.CreateUsdcAsset(ctx, assetsKeeper))
	require.NoError(t, assetsKeeper.CreateAssetPolicy(ctx, assettypes.AssetPolicyUsdc))

	owner := sampletest.AccAddress()
	ownerAddress := sdk.MustAccAddressFromBech32(owner)
	spotID := types.SubaccountId{Owner: owner, Number: 1}
	k.SetSubaccount(ctx, types.Subaccount{Id: &spotID, AccountType: types.AccountType_ACCOUNT_TYPE_SPOT})
	k.SetTypedSubaccount(ctx, owner, types.AccountType_ACCOUNT_TYPE_SPOT, spotID)
	require.NoError(t, banktest.FundAccount(
		ctx,
		ownerAddress,
		sdk.NewCoins(sdk.NewCoin(constants.Usdc.Denom, sdkmath.NewInt(100))),
		*bankKeeper,
	))
	require.NoError(t, k.DepositFundsFromBankToSubaccount(
		ctx,
		ownerAddress,
		spotID,
		constants.Usdc.Id,
		big.NewInt(100),
	))

	policy := assettypes.AssetPolicyUsdc
	policy.Status = assettypes.AssetPolicyStatus_ASSET_POLICY_STATUS_PAUSED
	policy.DepositsEnabled = false
	policy.SpotTradingEnabled = false
	require.NoError(t, assetsKeeper.UpdateAssetPolicy(ctx, policy))

	err := k.DepositFundsFromBankToSubaccount(
		ctx,
		ownerAddress,
		spotID,
		constants.Usdc.Id,
		big.NewInt(1),
	)
	require.ErrorIs(t, err, assettypes.ErrAssetSpotTradingDisabled)

	require.NoError(t, k.WithdrawFundsFromSubaccountToBank(
		ctx,
		spotID,
		ownerAddress,
		constants.Usdc.Id,
		big.NewInt(100),
	))
	spotSubaccount := k.GetSubaccount(ctx, spotID)
	require.Zero(t, spotSubaccount.GetUsdcPosition().Sign())
	require.Equal(t, int64(100), bankKeeper.GetBalance(ctx, ownerAddress, constants.Usdc.Denom).Amount.Int64())
}
