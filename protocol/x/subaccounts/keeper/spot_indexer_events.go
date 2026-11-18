package keeper

import (
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	events "github.com/dydxprotocol/v4-chain/protocol/indexer/events"
	manager "github.com/dydxprotocol/v4-chain/protocol/indexer/indexer_manager"
	spot "github.com/dydxprotocol/v4-chain/protocol/indexer/spot/v1"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"math/big"
)

// BusinessAccountRef resolves the same typed mappings used by transfer validation.
func (k Keeper) BusinessAccountRef(ctx sdk.Context, id types.SubaccountId) *spot.AccountRef {
	s := k.GetSubaccount(ctx, id)
	return &spot.AccountRef{Owner: id.Owner, Number: id.Number, AccountType: uint32(k.getTransferAccountType(ctx, id, s.AccountType)), EndpointKind: "subaccount"}
}
func (k Keeper) emitBusinessBalance(ctx sdk.Context, id types.SubaccountId, asset uint32) {
	s := k.GetSubaccount(ctx, id)
	ref := k.BusinessAccountRef(ctx, id)
	if !types.AccountType(ref.AccountType).IsBusinessAccountType() {
		return
	}
	total, reserved := new(big.Int), new(big.Int)
	for _, p := range s.AssetPositions {
		if p.AssetId == asset {
			total.Set(p.GetBigQuantums())
			if p.StatefulReservedQuantums.BigInt() != nil {
				reserved.Set(p.StatefulReservedQuantums.BigInt())
			}
			break
		}
	}
	e := &spot.BusinessBalanceEventV1{Account: ref, AssetId: asset, TotalQuantums: total.String(), StatefulReservedQuantums: reserved.String(), OrderEpoch: k.GetSpotOrderEpoch(ctx, id, asset)}
	k.GetIndexerEventManager().AddTxnEvent(ctx, events.SubtypeSpotBalance, events.SpotEventVersion, manager.GetBytes(e))
}
func (k Keeper) emitBusinessAccount(ctx sdk.Context, id types.SubaccountId, kind types.AccountType) {
	e := &spot.BusinessAccountEventV1{Account: &spot.AccountRef{Owner: id.Owner, Number: id.Number, AccountType: uint32(kind), EndpointKind: "subaccount"}, Transition: "created"}
	k.GetIndexerEventManager().AddTxnEvent(ctx, events.SubtypeSpotAccount, events.SpotEventVersion, manager.GetBytes(e))
}

func (k Keeper) emitSpotFeeTransfer(ctx sdk.Context, asset uint32, amount *big.Int) {
	e := &spot.BusinessTransferEventV1{Sender: &spot.AccountRef{Owner: types.ModuleAddress.String(), EndpointKind: "module"}, Recipient: &spot.AccountRef{Owner: authtypes.NewModuleAddress(authtypes.FeeCollectorName).String(), EndpointKind: "module"}, AssetId: asset, AmountQuantums: amount.String(), Reason: "fee"}
	k.GetIndexerEventManager().AddTxnEvent(ctx, events.SubtypeSpotTransfer, events.SpotEventVersion, manager.GetBytes(e))
}

// EmitBusinessGenesisSnapshot publishes a replayable business-account baseline
// only after genesis mappings and order epochs have all been restored.
func (k Keeper) EmitBusinessGenesisSnapshot(ctx sdk.Context, id types.SubaccountId) bool {
	ref := k.BusinessAccountRef(ctx, id)
	kind := types.AccountType(ref.AccountType)
	if !kind.IsBusinessAccountType() {
		return false
	}
	k.emitBusinessAccount(ctx, id, kind)
	s := k.GetSubaccount(ctx, id)
	for _, p := range s.AssetPositions {
		k.emitBusinessBalance(ctx, id, p.AssetId)
	}
	return true
}
