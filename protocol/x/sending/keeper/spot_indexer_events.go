package keeper

import (
	sdk "github.com/cosmos/cosmos-sdk/types"
	events "github.com/dydxprotocol/v4-chain/protocol/indexer/events"
	manager "github.com/dydxprotocol/v4-chain/protocol/indexer/indexer_manager"
	spot "github.com/dydxprotocol/v4-chain/protocol/indexer/spot/v1"
	satypes "github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"math/big"
)

// Legacy adapters without typed-account support retain their original events.
type businessAccountReader interface {
	BusinessAccountRef(sdk.Context, satypes.SubaccountId) *spot.AccountRef
}

func (k Keeper) businessRef(ctx sdk.Context, id satypes.SubaccountId) *spot.AccountRef {
	if reader, ok := k.subaccountsKeeper.(businessAccountReader); ok {
		return reader.BusinessAccountRef(ctx, id)
	}
	return nil
}
func (k Keeper) emitBusinessTransfer(ctx sdk.Context, from, to *spot.AccountRef, asset uint32, amount *big.Int) {
	if from == nil || to == nil {
		return
	}
	business := func(a *spot.AccountRef) bool {
		return a.AccountType == uint32(satypes.AccountType_ACCOUNT_TYPE_FUNDING) || a.AccountType == uint32(satypes.AccountType_ACCOUNT_TYPE_SPOT)
	}
	if !business(from) && !business(to) {
		return
	}
	e := &spot.BusinessTransferEventV1{Sender: from, Recipient: to, AssetId: asset, AmountQuantums: amount.String(), Reason: "user_transfer", LegacyTransferEmitted: true}
	k.GetIndexerEventManager().AddTxnEvent(ctx, events.SubtypeSpotTransfer, events.SpotEventVersion, manager.GetBytes(e))
}
func fundingRef(id satypes.SubaccountId) *spot.AccountRef {
	return &spot.AccountRef{Owner: id.Owner, Number: id.Number, AccountType: uint32(satypes.AccountType_ACCOUNT_TYPE_FUNDING), EndpointKind: "subaccount"}
}
