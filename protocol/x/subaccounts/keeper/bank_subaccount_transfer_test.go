package keeper_test

import (
	"math/big"
	"strings"
	"testing"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	bankkeeper "github.com/cosmos/cosmos-sdk/x/bank/keeper"
	banktest "github.com/dydxprotocol/v4-chain/protocol/testutil/bank"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	keepertest "github.com/dydxprotocol/v4-chain/protocol/testutil/keeper"
	sampletest "github.com/dydxprotocol/v4-chain/protocol/testutil/sample"
	assetkeeper "github.com/dydxprotocol/v4-chain/protocol/x/assets/keeper"
	assettypes "github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts"
	subkeeper "github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/keeper"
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

func TestFirstBankDepositCreatesDefaultPerpetual(t *testing.T) {
	ctx, k, _, _, _, bankKeeper, assetsKeeper, _, _, _, _ :=
		keepertest.SubaccountsKeepers(t, true)
	require.NoError(t, keepertest.CreateUsdcAsset(ctx, assetsKeeper))
	require.NoError(t, assetsKeeper.CreateAssetPolicy(ctx, assettypes.AssetPolicyUsdc))
	owner := sdk.MustAccAddressFromBech32(sampletest.AccAddress())
	id := types.SubaccountId{Owner: owner.String(), Number: 0}
	require.Error(t, k.DepositFundsFromBankToSubaccount(ctx, owner, id, constants.Usdc.Id, big.NewInt(1)))
	require.Equal(t, types.AccountType_ACCOUNT_TYPE_UNSPECIFIED, k.GetSubaccount(ctx, id).AccountType)

	require.NoError(t, banktest.FundAccount(ctx, owner,
		sdk.NewCoins(sdk.NewCoin(constants.Usdc.Denom, sdkmath.NewInt(1000))), *bankKeeper))
	require.NoError(t, k.DepositFundsFromBankToSubaccount(ctx, owner, id, constants.Usdc.Id, big.NewInt(500)))
	account := k.GetSubaccount(ctx, id)
	require.Equal(t, types.AccountType_ACCOUNT_TYPE_PERPETUAL, account.AccountType)
	require.Equal(t, int64(500), account.GetUsdcPosition().Int64())
	require.NoError(t, k.WithdrawFundsFromSubaccountToBank(ctx, id, owner, constants.Usdc.Id, big.NewInt(500)))
	require.Equal(t, types.AccountType_ACCOUNT_TYPE_PERPETUAL, k.GetSubaccount(ctx, id).AccountType)
}

func setupFirstDepositAccounts(t *testing.T) (
	sdk.Context,
	*subkeeper.Keeper,
	*bankkeeper.BaseKeeper,
	*assetkeeper.Keeper,
) {
	t.Helper()
	ctx, k, _, _, _, bankKeeper, assetsKeeper, _, _, _, _ :=
		keepertest.SubaccountsKeepers(t, true)
	require.NoError(t, keepertest.CreateUsdcAsset(ctx, assetsKeeper))
	require.NoError(t, assetsKeeper.CreateAssetPolicy(ctx, assettypes.AssetPolicyUsdc))
	return ctx, k, bankKeeper, assetsKeeper
}

func fundUsdc(t *testing.T, ctx sdk.Context, bankKeeper *bankkeeper.BaseKeeper, owner sdk.AccAddress, amount int64) {
	t.Helper()
	require.NoError(t, banktest.FundAccount(ctx, owner,
		sdk.NewCoins(sdk.NewCoin(constants.Usdc.Denom, sdkmath.NewInt(amount))), *bankKeeper))
}

func requireFirstDepositRolledBack(
	t *testing.T,
	ctx sdk.Context,
	k *subkeeper.Keeper,
	bankKeeper *bankkeeper.BaseKeeper,
	ids []types.SubaccountId,
	funded sdk.AccAddress,
	balance int64,
) {
	t.Helper()
	for _, id := range ids {
		require.Equal(t, types.AccountType_ACCOUNT_TYPE_UNSPECIFIED, k.GetSubaccount(ctx, id).AccountType)
		_, exists := k.GetTypedSubaccount(ctx, id.Owner, types.AccountType_ACCOUNT_TYPE_SPOT)
		require.False(t, exists)
	}
	require.Equal(t, balance, bankKeeper.GetBalance(ctx, funded, constants.Usdc.Denom).Amount.Int64())
	require.Zero(t, bankKeeper.GetBalance(ctx, types.ModuleAddress, constants.Usdc.Denom).Amount.Int64())
	for _, event := range ctx.EventManager().Events() {
		require.NotEqual(t, "default_perpetual_account_created", event.Type)
	}
}

func TestFirstBankDepositNegativeCasesDoNotCreateAccount(t *testing.T) {
	t.Run("insufficient balance", func(t *testing.T) {
		ctx, k, bankKeeper, _ := setupFirstDepositAccounts(t)
		owner := sdk.MustAccAddressFromBech32(sampletest.AccAddress())
		id := types.SubaccountId{Owner: owner.String(), Number: 0}
		fundUsdc(t, ctx, bankKeeper, owner, 1000)

		err := k.DepositFundsFromBankToSubaccount(ctx, owner, id, constants.Usdc.Id, big.NewInt(1001))
		require.Error(t, err)
		require.Contains(t, strings.ToLower(err.Error()), "insufficient")
		requireFirstDepositRolledBack(t, ctx, k, bankKeeper, []types.SubaccountId{id}, owner, 1000)
	})

	t.Run("perpetual admission paused", func(t *testing.T) {
		ctx, k, bankKeeper, assetsKeeper := setupFirstDepositAccounts(t)
		owner := sdk.MustAccAddressFromBech32(sampletest.AccAddress())
		id := types.SubaccountId{Owner: owner.String(), Number: 0}
		fundUsdc(t, ctx, bankKeeper, owner, 1000)
		policy := assettypes.AssetPolicyUsdc
		policy.Status = assettypes.AssetPolicyStatus_ASSET_POLICY_STATUS_PAUSED
		require.NoError(t, assetsKeeper.UpdateAssetPolicy(ctx, policy))

		err := k.DepositFundsFromBankToSubaccount(ctx, owner, id, constants.Usdc.Id, big.NewInt(100))
		require.ErrorIs(t, err, assettypes.ErrAssetPerpetualDisabled)
		requireFirstDepositRolledBack(t, ctx, k, bankKeeper, []types.SubaccountId{id}, owner, 1000)
	})

	t.Run("third party", func(t *testing.T) {
		ctx, k, bankKeeper, _ := setupFirstDepositAccounts(t)
		owner := sampletest.AccAddress()
		sender := sdk.MustAccAddressFromBech32(sampletest.AccAddress())
		id := types.SubaccountId{Owner: owner, Number: 0}
		senderID := types.SubaccountId{Owner: sender.String(), Number: 0}
		fundUsdc(t, ctx, bankKeeper, sender, 1000)

		err := k.DepositFundsFromBankToSubaccount(ctx, sender, id, constants.Usdc.Id, big.NewInt(100))
		require.ErrorIs(t, err, types.ErrDepositOwnerMismatch)
		requireFirstDepositRolledBack(t, ctx, k, bankKeeper, []types.SubaccountId{id, senderID}, sender, 1000)
		require.Zero(t, bankKeeper.GetBalance(ctx, sdk.MustAccAddressFromBech32(owner), constants.Usdc.Denom).Amount.Int64())
	})

	t.Run("non-zero target", func(t *testing.T) {
		ctx, k, bankKeeper, _ := setupFirstDepositAccounts(t)
		owner := sdk.MustAccAddressFromBech32(sampletest.AccAddress())
		target := types.SubaccountId{Owner: owner.String(), Number: 2}
		defaultID := types.SubaccountId{Owner: owner.String(), Number: 0}
		fundUsdc(t, ctx, bankKeeper, owner, 1000)

		err := k.DepositFundsFromBankToSubaccount(ctx, owner, target, constants.Usdc.Id, big.NewInt(100))
		require.ErrorIs(t, err, types.ErrBankTransferSubaccountNotFound)
		requireFirstDepositRolledBack(t, ctx, k, bankKeeper, []types.SubaccountId{target, defaultID}, owner, 1000)
	})
}

func TestEnsureDepositBusinessAccountsReuseAndRejectConflicts(t *testing.T) {
	ctx, k, _, _, _, _, _, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
	owner := sampletest.AccAddress()
	spot := types.AccountType_ACCOUNT_TYPE_SPOT
	perp := types.AccountType_ACCOUNT_TYPE_PERPETUAL
	other := types.SubaccountId{Owner: owner, Number: 1}
	k.SetSubaccount(ctx, types.Subaccount{Id: &other, AccountType: spot})

	spotID, created, err := k.EnsureSpotSubaccount(ctx, owner)
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, uint32(2), spotID.Number)
	perpID, created, err := k.EnsureDefaultPerpetualSubaccount(ctx, owner)
	require.NoError(t, err)
	require.True(t, created)
	require.Equal(t, uint32(0), perpID.Number)
	require.Equal(t, perp, k.GetSubaccount(ctx, perpID).AccountType)

	existing, created, err := k.EnsureSpotSubaccount(ctx, owner)
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, spotID, existing)
	existing, created, err = k.EnsureDefaultPerpetualSubaccount(ctx, owner)
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, perpID, existing)

	conflict := types.SubaccountId{Owner: sampletest.AccAddress()}
	k.SetSubaccount(ctx, types.Subaccount{Id: &conflict, AccountType: spot})
	_, _, err = k.EnsureDefaultPerpetualSubaccount(ctx, conflict.Owner)
	require.Error(t, err)
	require.Equal(t, spot, k.GetSubaccount(ctx, conflict).AccountType)
	exportCtx, exportKeeper, _, _, _, _, _, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
	id, _, err := exportKeeper.EnsureDefaultPerpetualSubaccount(exportCtx, owner)
	require.NoError(t, err)
	genesis := subaccounts.ExportGenesis(exportCtx, *exportKeeper)
	importCtx, importKeeper, _, _, _, _, _, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
	subaccounts.InitGenesis(importCtx, *importKeeper, *genesis)
	require.Equal(t, perp, importKeeper.GetSubaccount(importCtx, id).AccountType)
}
