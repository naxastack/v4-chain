package keeper

import (
	sdk "github.com/cosmos/cosmos-sdk/types"
	events "github.com/dydxprotocol/v4-chain/protocol/indexer/events"
	manager "github.com/dydxprotocol/v4-chain/protocol/indexer/indexer_manager"
	spot "github.com/dydxprotocol/v4-chain/protocol/indexer/spot/v1"
	"github.com/dydxprotocol/v4-chain/protocol/x/clob/types"
	satypes "github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"strconv"
)

func spotOrderRef(id types.OrderId) *spot.SpotOrderRef {
	return &spot.SpotOrderRef{Account: &spot.AccountRef{Owner: id.SubaccountId.Owner, Number: id.SubaccountId.Number, AccountType: uint32(satypes.AccountType_ACCOUNT_TYPE_SPOT), EndpointKind: "subaccount"}, ClientId: id.ClientId, OrderFlags: id.OrderFlags, ClobPairId: id.ClobPairId}
}
func (k Keeper) emitSpotFill(ctx sdk.Context, m *types.MatchWithOrders, maker, taker satypes.BaseQuantums) {
	f := m.SpotFill
	s := f.Settlement
	e := &spot.SpotFillEventV1{MakerOrder: spotOrderRef(m.MakerOrder.MustGetOrder().OrderId), TakerOrder: spotOrderRef(m.TakerOrder.MustGetOrder().OrderId), BaseAssetId: s.BaseAssetId, QuoteAssetId: s.QuoteAssetId, BaseQuantums: s.BaseQuantums.String(), QuoteQuantums: s.QuoteQuantums.String(), MakerFeeQuoteQuantums: strconv.FormatInt(m.MakerFee, 10), TakerFeeQuoteQuantums: strconv.FormatInt(m.TakerFee, 10), TradingFeePpm: f.TradingFeePpm, TotalFilledMaker: strconv.FormatUint(maker.ToUint64(), 10), TotalFilledTaker: strconv.FormatUint(taker.ToUint64(), 10)}
	k.GetIndexerEventManager().AddTxnEvent(ctx, events.SubtypeSpotFill, events.SpotEventVersion, manager.GetBytes(e))
}
func (k Keeper) emitSpotOperationSkipped(ctx sdk.Context, id types.OrderId, index uint32, reason string) {
	e := &spot.SpotOperationSkippedEventV1{Order: spotOrderRef(id), OperationIndex: index, Reason: reason}
	k.GetIndexerEventManager().AddTxnEvent(ctx, events.SubtypeSpotOperationSkipped, events.SpotEventVersion, manager.GetBytes(e))
}

// EmitSpotOrderPlacement records one committed long-term spot placement.
func (k Keeper) EmitSpotOrderPlacement(ctx sdk.Context, order types.Order) {
	_, filled, _ := k.GetOrderFillAmount(ctx, order.OrderId)
	remaining := order.Quantums
	if filled.ToUint64() <= remaining {
		remaining -= filled.ToUint64()
	} else {
		remaining = 0
	}
	e := &spot.SpotOrderEventV1{Order: spotOrderRef(order.OrderId), Side: uint32(order.Side), Quantums: strconv.FormatUint(order.Quantums, 10), Subticks: strconv.FormatUint(order.Subticks, 10), TotalFilled: strconv.FormatUint(filled.ToUint64(), 10), RemainingQuantums: strconv.FormatUint(remaining, 10), Transition: "placed", GoodTilBlockTime: uint64(order.GetGoodTilBlockTime()), OrderEpoch: order.OrderEpoch, MaxTradingFeePpm: order.MaxTradingFeePpm, SnapshotAvailable: true}
	k.GetIndexerEventManager().AddTxnEvent(ctx, events.SubtypeSpotOrder, events.SpotEventVersion, manager.GetBytes(e))
}

// EmitSpotOrderRemoval emits an identity tombstone; prior placement contains the immutable order.
func (k Keeper) EmitSpotOrderRemoval(ctx sdk.Context, id types.OrderId, reason string, block bool) bool {
	pair, ok := k.GetClobPair(ctx, types.ClobPairId(id.ClobPairId))
	if !ok || pair.GetSpotClobMetadata() == nil {
		return false
	}
	e := &spot.SpotOrderEventV1{Order: spotOrderRef(id), Transition: "removed", Reason: reason, SnapshotAvailable: false}
	if block {
		k.GetIndexerEventManager().AddBlockEvent(ctx, events.SubtypeSpotOrder, manager.IndexerTendermintEvent_BLOCK_EVENT_END_BLOCK, events.SpotEventVersion, manager.GetBytes(e))
	} else {
		k.GetIndexerEventManager().AddTxnEvent(ctx, events.SubtypeSpotOrder, events.SpotEventVersion, manager.GetBytes(e))
	}
	return true
}
func (k Keeper) emitSpotMarket(ctx sdk.Context, pair types.ClobPair) {
	k.emitSpotMarketAt(ctx, pair, false)
}
func (k Keeper) emitSpotMarketAt(ctx sdk.Context, pair types.ClobPair, block bool) {
	m := pair.GetSpotClobMetadata()
	if m == nil {
		return
	}
	state, _ := k.GetSpotPairLifecycleState(ctx, pair.GetClobPairId())
	cursor, found := k.GetSpotDelistCursor(ctx, pair.Id)
	e := &spot.SpotMarketEventV1{ClobPairId: pair.Id, BaseAssetId: m.BaseAssetId, QuoteAssetId: m.QuoteAssetId, Status: uint32(pair.Status), PauseSource: uint32(state.PauseSource), FinalSettlementStarted: state.FinalSettlementStarted, StepBaseQuantums: strconv.FormatUint(pair.StepBaseQuantums, 10), SubticksPerTick: strconv.FormatUint(uint64(pair.SubticksPerTick), 10), QuantumConversionExponent: pair.QuantumConversionExponent, DelistCompleted: found && cursor.Completed}
	if found && cursor.NextOrderId.SubaccountId.Owner != "" {
		e.DelistNextOrder = spotOrderRef(cursor.NextOrderId)
	}
	if block {
		k.GetIndexerEventManager().AddBlockEvent(ctx, events.SubtypeSpotMarket, manager.IndexerTendermintEvent_BLOCK_EVENT_END_BLOCK, events.SpotEventVersion, manager.GetBytes(e))
	} else {
		k.GetIndexerEventManager().AddTxnEvent(ctx, events.SubtypeSpotMarket, events.SpotEventVersion, manager.GetBytes(e))
	}
}
