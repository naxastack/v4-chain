package keeper_test

import (
	"math/big"
	"testing"

	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/dydxprotocol/v4-chain/protocol/lib"
	authtest "github.com/dydxprotocol/v4-chain/protocol/testutil/auth"
	banktest "github.com/dydxprotocol/v4-chain/protocol/testutil/bank"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	keepertest "github.com/dydxprotocol/v4-chain/protocol/testutil/keeper"
	sampletest "github.com/dydxprotocol/v4-chain/protocol/testutil/sample"
	testutil "github.com/dydxprotocol/v4-chain/protocol/testutil/util"
	assettypes "github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
	subaccountskeeper "github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/keeper"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"github.com/stretchr/testify/require"
)

func setTransferTestSubaccount(
	k *subaccountskeeper.Keeper,
	ctx sdk.Context,
	id types.SubaccountId,
	accountType types.AccountType,
	quantums int64,
) {
	subaccount := types.Subaccount{Id: &id, AccountType: accountType}
	if quantums != 0 {
		subaccount.AssetPositions = testutil.CreateUsdcAssetPositions(big.NewInt(quantums))
	}
	k.SetSubaccount(ctx, subaccount)
	if accountType.IsBusinessAccountType() {
		k.SetTypedSubaccount(ctx, id.Owner, accountType, id)
	}
}

func getTransferTestUsdcBalance(
	k *subaccountskeeper.Keeper,
	ctx sdk.Context,
	id types.SubaccountId,
) int64 {
	subaccount := k.GetSubaccount(ctx, id)
	return subaccount.GetUsdcPosition().Int64()
}

func TestTypedTransferRouteMatrix(t *testing.T) {
	tests := []struct {
		name          string
		senderType    types.AccountType
		recipientType types.AccountType
		wantErr       error
	}{
		{
			name:          "spot to perpetual is rejected",
			senderType:    types.AccountType_ACCOUNT_TYPE_SPOT,
			recipientType: types.AccountType_ACCOUNT_TYPE_PERPETUAL,
			wantErr:       types.ErrTypedTransferRouteNotAllowed,
		},
		{
			name:          "perpetual to spot is rejected",
			senderType:    types.AccountType_ACCOUNT_TYPE_PERPETUAL,
			recipientType: types.AccountType_ACCOUNT_TYPE_SPOT,
			wantErr:       types.ErrTypedTransferRouteNotAllowed,
		},
		{
			name:          "spot to spot is rejected",
			senderType:    types.AccountType_ACCOUNT_TYPE_SPOT,
			recipientType: types.AccountType_ACCOUNT_TYPE_SPOT,
			wantErr:       types.ErrTypedTransferRouteNotAllowed,
		},
		{
			name:          "business transfer across owners is rejected",
			senderType:    types.AccountType_ACCOUNT_TYPE_SPOT,
			recipientType: types.AccountType_ACCOUNT_TYPE_SPOT,
			wantErr:       types.ErrTypedTransferOwnerMismatch,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, k, _, _, _, _, assetsKeeper, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
			require.NoError(t, keepertest.CreateUsdcAsset(ctx, assetsKeeper))
			require.NoError(t, assetsKeeper.CreateAssetPolicy(ctx, assettypes.AssetPolicyUsdc))
			senderOwner := sampletest.AccAddress()
			recipientOwner := senderOwner
			if tt.wantErr == types.ErrTypedTransferOwnerMismatch {
				recipientOwner = sampletest.AccAddress()
			}
			senderID := types.SubaccountId{Owner: senderOwner, Number: 1}
			recipientID := types.SubaccountId{Owner: recipientOwner, Number: 2}
			setTransferTestSubaccount(k, ctx, senderID, tt.senderType, 100)
			setTransferTestSubaccount(k, ctx, recipientID, tt.recipientType, 1)

			err := k.TransferFundsFromSubaccountToSubaccount(
				ctx,
				senderID,
				recipientID,
				assettypes.AssetUsdc.Id,
				big.NewInt(25),
			)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Equal(t, int64(100), getTransferTestUsdcBalance(k, ctx, senderID))
				require.Equal(t, int64(1), getTransferTestUsdcBalance(k, ctx, recipientID))
				return
			}
			require.NoError(t, err)
			require.Equal(t, int64(75), getTransferTestUsdcBalance(k, ctx, senderID))
			require.Equal(t, int64(26), getTransferTestUsdcBalance(k, ctx, recipientID))
		})
	}
}

func TestBankToPerpetualDepositMovesIsolatedCollateral(t *testing.T) {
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
		sdk.NewCoins(sdk.NewCoin(constants.Usdc.Denom, sdkmath.NewInt(500))),
		*bankKeeper,
	))
	require.NoError(t, banktest.FundAccount(
		ctx,
		isolatedPool,
		sdk.NewCoins(sdk.NewCoin(constants.Usdc.Denom, sdkmath.NewInt(700))),
		*bankKeeper,
	))

	require.NoError(t, k.DepositFundsFromBankToSubaccount(
		ctx, ownerAddress, perpetualID, assettypes.AssetUsdc.Id, big.NewInt(500),
	))
	require.Equal(t, int64(1100), getTransferTestUsdcBalance(k, ctx, perpetualID))
	require.Equal(t, int64(0), bankKeeper.GetBalance(ctx, ownerAddress, constants.Usdc.Denom).Amount.Int64())
	require.Equal(t, int64(1200), bankKeeper.GetBalance(ctx, isolatedPool, constants.Usdc.Denom).Amount.Int64())
}
