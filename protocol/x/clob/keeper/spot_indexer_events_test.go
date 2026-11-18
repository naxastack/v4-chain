package keeper_test

import (
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/dtypes"
	spot "github.com/dydxprotocol/v4-chain/protocol/indexer/spot/v1"
	sample "github.com/dydxprotocol/v4-chain/protocol/testutil/sample"
	affiliate "github.com/dydxprotocol/v4-chain/protocol/x/affiliates/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/clob/types"
	fees "github.com/dydxprotocol/v4-chain/protocol/x/feetiers/types"
	satypes "github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestSpotFillEventPayloadAndOuterRollback(t *testing.T) {
	for _, failLater := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "later maker fails"}[failLater], func(t *testing.T) {
			f := newSpotSettlementFixture(t, 10, 100, 10, true)
			manager := f.keepers.ClobKeeper.GetIndexerEventManager()
			manager.ClearEvents(f.ctx)
			child, commit := f.ctx.CacheContext()
			fills := []types.MakerFill{{MakerOrderId: f.sellerOrder.OrderId, FillAmount: 10}}
			if failLater {
				missing := f.sellerOrder.OrderId
				missing.ClientId += 100
				fills = append(fills, types.MakerFill{MakerOrderId: missing, FillAmount: 1})
			}
			err := f.keepers.ClobKeeper.PersistMatchOrdersToState(child, &types.MatchOrders{TakerOrderId: f.buyerOrder.OrderId, Fills: fills}, nil, nil, affiliate.AffiliateParameters{})
			if failLater {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			n := 0
			for _, e := range manager.ProduceBlock(child).Events {
				require.NotEqual(t, "order_fill", e.Subtype)
				if e.Subtype != "spot_fill" {
					continue
				}
				n++
				var fill spot.SpotFillEventV1
				require.NoError(t, proto.Unmarshal(e.DataBytes, &fill))
				require.Equal(t, "10", fill.BaseQuantums)
				require.Equal(t, "20", fill.QuoteQuantums)
				require.Equal(t, "1", fill.MakerFeeQuoteQuantums)
				require.Equal(t, "1", fill.TakerFeeQuoteQuantums)
				require.Equal(t, uint32(1000), fill.TradingFeePpm)
				require.Equal(t, "10", fill.TotalFilledMaker)
				require.Equal(t, "10", fill.TotalFilledTaker)
			}
			require.Equal(t, 1, n)
			require.Empty(t, manager.ProduceBlock(f.ctx).Events)
			if failLater {
				_, amount, _ := f.keepers.ClobKeeper.GetOrderFillAmount(f.ctx, f.buyerOrder.OrderId)
				require.Zero(t, amount)
			} else {
				commit()
				require.NotEmpty(t, manager.ProduceBlock(f.ctx).Events)
			}
		})
	}
}

func TestSpotSkipEventsAllReasons(t *testing.T) {
	reasons := []string{"INSUFFICIENT_BALANCE", "ORDER_EPOCH_MISMATCH", "ORDER_LIFECYCLE_INVALID", "MARKET_NOT_TRADABLE", "ASSET_NOT_TRADABLE", "FEE_CAP_EXCEEDED", "QUOTE_NOT_POSITIVE", "SELLER_NET_QUOTE_NOT_POSITIVE"}
	for _, reason := range reasons {
		t.Run(reason, func(t *testing.T) {
			f := newSpotSettlementFixture(t, 10, 100, 10, true)
			m := f.keepers.ClobKeeper.GetIndexerEventManager()
			buyer := f.buyerOrder
			var prefix []types.InternalOperation
			switch reason {
			case "INSUFFICIENT_BALANCE":
				b := f.keepers.SubaccountsKeeper.GetSubaccount(f.ctx, f.buyerId)
				requireAssetPosition(t, b, 0).Quantums = dtypes.NewInt(5)
				f.keepers.SubaccountsKeeper.SetSubaccount(f.ctx, b)
			case "ORDER_EPOCH_MISMATCH":
				f.keepers.ClobKeeper.MustRemoveStatefulOrder(f.ctx, buyer.OrderId)
				buyer = makeSpotShortTermOrder(f, buyer)
				epoch := f.keepers.SubaccountsKeeper.GetSpotOrderEpoch(f.ctx, f.buyerId, 0)
				f.keepers.SubaccountsKeeper.SetSpotOrderEpoch(f.ctx, f.buyerId, 0, epoch+1)
				prefix = append(prefix, types.NewShortTermOrderPlacementInternalOperation(buyer))
			case "ORDER_LIFECYCLE_INVALID":
				f.keepers.ClobKeeper.MustRemoveStatefulOrder(f.ctx, buyer.OrderId)
			case "MARKET_NOT_TRADABLE":
				pair, _ := f.keepers.ClobKeeper.GetClobPair(f.ctx, types.ClobPairId(buyer.OrderId.ClobPairId))
				pair.Status = types.ClobPair_STATUS_CANCEL_ONLY
				f.keepers.ClobKeeper.SetClobPair(f.ctx, pair)
			case "ASSET_NOT_TRADABLE":
				policy, _ := f.keepers.AssetsKeeper.GetAssetPolicy(f.ctx, 1)
				policy.SpotTradingEnabled = false
				require.NoError(t, f.keepers.AssetsKeeper.UpdateAssetPolicy(f.ctx, policy))
			case "FEE_CAP_EXCEEDED":
				buyer.MaxTradingFeePpm = 1
				f.keepers.ClobKeeper.SetLongTermOrderPlacement(f.ctx, buyer, 10)
			case "QUOTE_NOT_POSITIVE":
				pair, _ := f.keepers.ClobKeeper.GetClobPair(f.ctx, types.ClobPairId(buyer.OrderId.ClobPairId))
				pair.QuantumConversionExponent = -4
				f.keepers.ClobKeeper.SetClobPair(f.ctx, pair)
			case "SELLER_NET_QUOTE_NOT_POSITIVE":
				require.NoError(t, f.keepers.FeeTiersKeeper.SetSpotFeeParams(f.ctx, fees.SpotFeeParams{TradingFeePpm: 1000000}))
				buyer.MaxTradingFeePpm = 1000000
				seller := f.sellerOrder
				seller.MaxTradingFeePpm = 1000000
				f.keepers.ClobKeeper.SetLongTermOrderPlacement(f.ctx, buyer, 10)
				f.keepers.ClobKeeper.SetLongTermOrderPlacement(f.ctx, seller, 10)
			}
			beforeBuyer := f.keepers.SubaccountsKeeper.GetSubaccount(f.ctx, f.buyerId)
			beforeSeller := f.keepers.SubaccountsKeeper.GetSubaccount(f.ctx, f.sellerId)
			m.ClearEvents(f.ctx)
			ops := append(prefix, types.NewMatchOrdersInternalOperation(buyer, []types.MakerFill{{MakerOrderId: f.sellerOrder.OrderId, FillAmount: 10}}))
			results, e := f.keepers.ClobKeeper.ProcessInternalOperationsWithResults(f.ctx, ops)
			require.NoError(t, e)
			last := results[len(results)-1]
			require.Equal(t, types.OperationExecutionStatusSkipped, last.Status)
			require.Equal(t, reason, string(last.SkipReason))
			events := m.ProduceBlock(f.ctx).Events
			require.Len(t, events, 1)
			require.Equal(t, "spot_operation_skipped", events[0].Subtype)
			var skip spot.SpotOperationSkippedEventV1
			require.NoError(t, proto.Unmarshal(events[0].DataBytes, &skip))
			require.Equal(t, reason, skip.Reason)
			require.Equal(t, uint32(len(prefix)), skip.OperationIndex)
			require.Equal(t, beforeBuyer, f.keepers.SubaccountsKeeper.GetSubaccount(f.ctx, f.buyerId))
			require.Equal(t, beforeSeller, f.keepers.SubaccountsKeeper.GetSubaccount(f.ctx, f.sellerId))
		})
	}
}
func TestSpotOrderAndMarketEventsAreTransactional(t *testing.T) {
	f := newSpotSettlementFixture(t, 10, 100, 10, true)
	m := f.keepers.ClobKeeper.GetIndexerEventManager()
	m.ClearEvents(f.ctx)
	child, commit := f.ctx.CacheContext()
	f.keepers.ClobKeeper.EmitSpotOrderPlacement(child, f.buyerOrder)
	require.True(t, f.keepers.ClobKeeper.EmitSpotOrderRemoval(child, f.buyerOrder.OrderId, "expired", true))
	require.NoError(t, f.keepers.ClobKeeper.AdvanceSpotAssetLifecycle(child, types.ClobPairId(f.buyerOrder.OrderId.ClobPairId), types.ClobPair_STATUS_CANCEL_ONLY))
	require.NoError(t, f.keepers.ClobKeeper.AdvanceSpotAssetLifecycle(child, types.ClobPairId(f.buyerOrder.OrderId.ClobPairId), types.ClobPair_STATUS_CANCEL_ONLY))
	events := m.ProduceBlock(child).Events
	require.Len(t, events, 3)
	var placed, removed spot.SpotOrderEventV1
	require.NoError(t, proto.Unmarshal(events[0].DataBytes, &placed))
	require.True(t, placed.SnapshotAvailable)
	require.Equal(t, "10", placed.Quantums)
	require.NoError(t, proto.Unmarshal(events[1].DataBytes, &removed))
	require.False(t, removed.SnapshotAvailable)
	require.Equal(t, "expired", removed.Reason)
	require.Equal(t, "spot_market", events[2].Subtype)
	require.Empty(t, m.ProduceBlock(f.ctx).Events)
	commit()
	require.Len(t, m.ProduceBlock(f.ctx).Events, 3)
}

func TestSpotMarketCreationPathsAndGenesisSilence(t *testing.T) {
	f := newSpotSettlementFixture(t, 10, 100, 10, true)
	m := f.keepers.ClobKeeper.GetIndexerEventManager()
	m.ClearEvents(f.ctx)
	pair := spotReservationTestPair()
	pair.Id += 10
	pair.Status = types.ClobPair_STATUS_CANCEL_ONLY
	_, e := f.keepers.ClobKeeper.CreateSpotClobPair(f.ctx, pair)
	require.NoError(t, e)
	pair.Id++
	_, e = f.keepers.ClobKeeper.CreateSpotClobPairAndMemStructs(f.ctx, pair)
	require.NoError(t, e)
	got := m.ProduceBlock(f.ctx).Events
	require.Len(t, got, 2)
	for _, event := range got {
		require.Equal(t, "spot_market", event.Subtype)
		var state spot.SpotMarketEventV1
		require.NoError(t, proto.Unmarshal(event.DataBytes, &state))
		require.Equal(t, uint32(types.ClobPair_STATUS_CANCEL_ONLY), state.Status)
	}
	m.ClearEvents(f.ctx)
	pair.Id++
	_, e = f.keepers.ClobKeeper.CreateSpotClobPairAndMemStructs(f.ctx.WithBlockHeight(0), pair)
	require.NoError(t, e)
	require.Empty(t, m.ProduceBlock(f.ctx).Events)
}

func TestSpotFillEventsOnePerSuccessfulMaker(t *testing.T) {
	f := newSpotSettlementFixture(t, 20, 100, 20, true)
	seller := f.sellerOrder
	seller.OrderId.ClientId += 100
	seller.OrderId.SubaccountId = satypes.SubaccountId{Owner: sample.AccAddress(), Number: 1}
	seller.Quantums = 10
	f.keepers.SubaccountsKeeper.SetSubaccount(f.ctx, satypes.Subaccount{Id: &seller.OrderId.SubaccountId, AccountType: satypes.AccountType_ACCOUNT_TYPE_SPOT, AssetPositions: []*satypes.AssetPosition{{AssetId: 1, Quantums: dtypes.NewInt(10), StatefulReservedQuantums: dtypes.ZeroInt()}}})
	require.NoError(t, f.keepers.ClobKeeper.PlaceStatefulOrder(f.ctx, &types.MsgPlaceOrder{Order: seller}, true))
	m := f.keepers.ClobKeeper.GetIndexerEventManager()
	m.ClearEvents(f.ctx)
	require.NoError(t, f.keepers.ClobKeeper.PersistMatchOrdersToState(f.ctx, &types.MatchOrders{TakerOrderId: f.buyerOrder.OrderId, Fills: []types.MakerFill{{MakerOrderId: f.sellerOrder.OrderId, FillAmount: 10}, {MakerOrderId: seller.OrderId, FillAmount: 10}}}, nil, nil, affiliate.AffiliateParameters{}))
	var fills []spot.SpotFillEventV1
	for _, event := range m.ProduceBlock(f.ctx).Events {
		require.NotEqual(t, "order_fill", event.Subtype)
		if event.Subtype == "spot_fill" {
			var v spot.SpotFillEventV1
			require.NoError(t, proto.Unmarshal(event.DataBytes, &v))
			fills = append(fills, v)
		}
	}
	require.Len(t, fills, 2)
	require.Equal(t, "10", fills[0].TotalFilledTaker)
	require.Equal(t, "20", fills[1].TotalFilledTaker)
}
func TestSpotDelistProgressSnapshotIsFinal(t *testing.T) {
	f := newSpotSettlementFixture(t, 10, 100, 10, true)
	id := types.ClobPairId(f.buyerOrder.OrderId.ClobPairId)
	require.NoError(t, f.keepers.ClobKeeper.AdvanceSpotAssetLifecycle(f.ctx, id, types.ClobPair_STATUS_FINAL_SETTLEMENT))
	m := f.keepers.ClobKeeper.GetIndexerEventManager()
	m.ClearEvents(f.ctx)
	removed := f.keepers.ClobKeeper.AdvanceSpotDelistOrders(f.ctx)
	require.Len(t, removed, 2)
	var markets []spot.SpotMarketEventV1
	for _, e := range m.ProduceBlock(f.ctx).Events {
		if e.Subtype == "spot_market" {
			var v spot.SpotMarketEventV1
			require.NoError(t, proto.Unmarshal(e.DataBytes, &v))
			markets = append(markets, v)
		}
	}
	require.Len(t, markets, 1)
	require.True(t, markets[0].DelistCompleted)
}
