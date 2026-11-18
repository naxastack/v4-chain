package keeper

import (
	sdk "github.com/cosmos/cosmos-sdk/types"
	events "github.com/dydxprotocol/v4-chain/protocol/indexer/events"
	manager "github.com/dydxprotocol/v4-chain/protocol/indexer/indexer_manager"
	spot "github.com/dydxprotocol/v4-chain/protocol/indexer/spot/v1"
	"github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
)

func (k Keeper) emitSpotAssetPolicy(ctx sdk.Context, p types.AssetPolicy) {
	if ctx.BlockHeight() == 0 {
		return
	}
	state, _ := k.GetAssetPolicyState(ctx, p.AssetId)
	e := &spot.SpotAssetPolicyEventV1{AssetId: p.AssetId, Status: uint32(p.Status), DepositsEnabled: p.DepositsEnabled, WithdrawalsEnabled: p.WithdrawalsEnabled, SpotTradingEnabled: p.SpotTradingEnabled, PerpetualEnabled: p.PerpetualEnabled, PolicyVersion: state.PolicyVersion, LifecycleVersion: state.LifecycleVersion}
	k.GetIndexerEventManager().AddTxnEvent(ctx, events.SubtypeSpotAssetPolicy, events.SpotEventVersion, manager.GetBytes(e))
}
