package keeper

import (
	"math/big"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
)

// DepositFundsFromBankToSubaccount atomically moves bank funds into an existing
// SPOT or PERPETUAL subaccount owned by the bank sender.
func (k Keeper) DepositFundsFromBankToSubaccount(
	ctx sdk.Context,
	fromAccount sdk.AccAddress,
	toSubaccountID types.SubaccountId,
	assetID uint32,
	quantums *big.Int,
) error {
	cacheCtx, write := ctx.CacheContext()

	if fromAccount.String() != toSubaccountID.Owner {
		return types.ErrDepositOwnerMismatch
	}
	if toSubaccountID.Number == 0 && !k.hasSubaccount(cacheCtx, toSubaccountID) {
		if _, _, err := k.EnsureDefaultPerpetualSubaccount(cacheCtx, toSubaccountID.Owner); err != nil {
			return err
		}
	}
	if err := k.validateBankDepositSubaccount(cacheCtx, toSubaccountID); err != nil {
		return err
	}
	if err := k.validateAssetForBankDeposit(cacheCtx, toSubaccountID, assetID); err != nil {
		return err
	}
	if err := k.depositFundsFromAccountToSubaccount(
		cacheCtx,
		fromAccount,
		toSubaccountID,
		assetID,
		quantums,
		true,
	); err != nil {
		return err
	}

	write()
	return nil
}

// WithdrawFundsFromSubaccountToBank atomically moves funds from an existing
// SPOT or PERPETUAL subaccount to a bank account.
// For SPOT, successful withdrawal increments the payment-asset order epoch.
func (k Keeper) WithdrawFundsFromSubaccountToBank(
	ctx sdk.Context,
	fromSubaccountID types.SubaccountId,
	toAccount sdk.AccAddress,
	assetID uint32,
	quantums *big.Int,
) error {
	cacheCtx, write := ctx.CacheContext()

	accountType, err := k.validateBankWithdrawSubaccount(cacheCtx, fromSubaccountID)
	if err != nil {
		return err
	}
	if err := k.assetsKeeper.ValidateAssetForWithdrawal(cacheCtx, assetID); err != nil {
		return err
	}
	if err := k.withdrawFundsFromSubaccountToAccount(
		cacheCtx,
		fromSubaccountID,
		toAccount,
		assetID,
		quantums,
		true,
	); err != nil {
		return err
	}
	if accountType == types.AccountType_ACCOUNT_TYPE_SPOT {
		if _, err := k.IncrementSpotOrderEpoch(cacheCtx, fromSubaccountID, assetID); err != nil {
			return err
		}
		k.emitBusinessBalance(cacheCtx, fromSubaccountID, assetID)
	}

	write()
	return nil
}

func (k Keeper) validateBankDepositSubaccount(ctx sdk.Context, id types.SubaccountId) error {
	if !k.hasSubaccount(ctx, id) {
		return types.ErrBankTransferSubaccountNotFound
	}
	subaccount := k.GetSubaccount(ctx, id)
	switch subaccount.AccountType {
	case types.AccountType_ACCOUNT_TYPE_SPOT:
		if !k.isCanonicalBusinessSubaccount(ctx, id, types.AccountType_ACCOUNT_TYPE_SPOT) {
			return types.ErrTypedTransferMappingInvalid
		}
		return nil
	case types.AccountType_ACCOUNT_TYPE_PERPETUAL:
		return nil
	default:
		return types.ErrBankTransferSubaccountRequired
	}
}

func (k Keeper) validateBankWithdrawSubaccount(
	ctx sdk.Context,
	id types.SubaccountId,
) (types.AccountType, error) {
	if !k.hasSubaccount(ctx, id) {
		return types.AccountType_ACCOUNT_TYPE_UNSPECIFIED, types.ErrBankTransferSubaccountNotFound
	}
	subaccount := k.GetSubaccount(ctx, id)
	switch subaccount.AccountType {
	case types.AccountType_ACCOUNT_TYPE_SPOT:
		if !k.isCanonicalBusinessSubaccount(ctx, id, types.AccountType_ACCOUNT_TYPE_SPOT) {
			return types.AccountType_ACCOUNT_TYPE_UNSPECIFIED, types.ErrTypedTransferMappingInvalid
		}
		return types.AccountType_ACCOUNT_TYPE_SPOT, nil
	case types.AccountType_ACCOUNT_TYPE_PERPETUAL:
		return types.AccountType_ACCOUNT_TYPE_PERPETUAL, nil
	default:
		return types.AccountType_ACCOUNT_TYPE_UNSPECIFIED, types.ErrBankTransferSubaccountRequired
	}
}

func (k Keeper) validateAssetForBankDeposit(
	ctx sdk.Context,
	id types.SubaccountId,
	assetID uint32,
) error {
	subaccount := k.GetSubaccount(ctx, id)
	switch subaccount.AccountType {
	case types.AccountType_ACCOUNT_TYPE_SPOT:
		return k.assetsKeeper.ValidateAssetForSpotTrading(ctx, assetID)
	case types.AccountType_ACCOUNT_TYPE_PERPETUAL:
		return k.assetsKeeper.ValidateAssetForPerpetual(ctx, assetID)
	default:
		return types.ErrBankTransferSubaccountRequired
	}
}
