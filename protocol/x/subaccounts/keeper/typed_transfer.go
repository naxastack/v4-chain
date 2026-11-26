package keeper

import (
	errorsmod "cosmossdk.io/errors"

	"cosmossdk.io/store/prefix"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
)

func (k Keeper) hasSubaccount(ctx sdk.Context, id types.SubaccountId) bool {
	store := prefix.NewStore(ctx.KVStore(k.storeKey), []byte(types.SubaccountKeyPrefix))
	return store.Has(id.ToStateKey())
}

// validateTypedTransfer validates business-account routing and returns whether
// the transfer uses the typed-account path. Transfers between perpetual or
// legacy unspecified accounts retain the existing behavior.
// FUNDING routes are disabled; SPOT↔PERPETUAL remains forbidden (use bank).
func (k Keeper) validateTypedTransfer(
	ctx sdk.Context,
	senderID types.SubaccountId,
	recipientID types.SubaccountId,
	assetID uint32,
) (bool, error) {
	sender := k.GetSubaccount(ctx, senderID)
	recipient := k.GetSubaccount(ctx, recipientID)
	senderType := k.getTransferAccountType(ctx, senderID, sender.AccountType)
	recipientType := k.getTransferAccountType(ctx, recipientID, recipient.AccountType)
	senderIsBusiness := senderType.IsBusinessAccountType()
	recipientIsBusiness := recipientType.IsBusinessAccountType()
	if !senderIsBusiness && !recipientIsBusiness {
		return false, nil
	}

	if !k.hasSubaccount(ctx, senderID) || !k.hasSubaccount(ctx, recipientID) {
		return true, types.ErrTypedTransferSubaccountNotFound
	}
	if senderID.Owner != recipientID.Owner {
		return true, types.ErrTypedTransferOwnerMismatch
	}

	// No subaccount↔subaccount business routes remain after disabling FUNDING.
	// SPOT↔PERPETUAL and any FUNDING edge must go through bank.
	_ = assetID
	return true, errorsmod.Wrapf(
		types.ErrTypedTransferRouteNotAllowed,
		"%s to %s",
		senderType.String(),
		recipientType.String(),
	)
}

func (k Keeper) isCanonicalBusinessSubaccount(
	ctx sdk.Context,
	id types.SubaccountId,
	accountType types.AccountType,
) bool {
	mappedID, exists := k.GetTypedSubaccount(ctx, id.Owner, accountType)
	return exists && mappedID == id
}

func (k Keeper) getTransferAccountType(
	ctx sdk.Context,
	id types.SubaccountId,
	storedType types.AccountType,
) types.AccountType {
	if storedType != types.AccountType_ACCOUNT_TYPE_UNSPECIFIED {
		return storedType
	}
	for _, accountType := range []types.AccountType{
		types.AccountType_ACCOUNT_TYPE_SPOT,
	} {
		mappedID, exists := k.GetTypedSubaccount(ctx, id.Owner, accountType)
		if exists && mappedID == id {
			return accountType
		}
	}
	return storedType
}
