package keeper_test

import (
	"github.com/cosmos/gogoproto/proto"
	spot "github.com/dydxprotocol/v4-chain/protocol/indexer/spot/v1"
	keepertest "github.com/dydxprotocol/v4-chain/protocol/testutil/keeper"
	"github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestAssetPolicyEventsAreFinalAndTransactional(t *testing.T) {
	ctx, k, _, _, _, _ := keepertest.AssetsKeepers(t, true)
	ctx = ctx.WithBlockHeight(1)
	require.NoError(t, keepertest.CreateUsdcAsset(ctx, k))
	m := k.GetIndexerEventManager()
	m.ClearEvents(ctx)
	child, commit := ctx.CacheContext()
	policy := testAssetPolicy(types.AssetUsdc.Id)
	require.NoError(t, k.CreateAssetPolicy(child, policy))
	require.NoError(t, k.UpdateAssetPolicy(child, policy)) // identical update has no event
	policy.Status = types.AssetPolicyStatus_ASSET_POLICY_STATUS_PAUSED
	require.NoError(t, k.UpdateAssetPolicy(child, policy))
	var got []spot.SpotAssetPolicyEventV1
	for _, e := range m.ProduceBlock(child).Events {
		if e.Subtype == "spot_asset_policy" {
			var v spot.SpotAssetPolicyEventV1
			require.NoError(t, proto.Unmarshal(e.DataBytes, &v))
			got = append(got, v)
		}
	}
	require.Len(t, got, 2)
	require.Equal(t, uint32(types.AssetPolicyStatus_ASSET_POLICY_STATUS_ACTIVE), got[0].Status)
	require.Equal(t, uint32(policy.Status), got[1].Status)
	require.Equal(t, policy.SpotTradingEnabled, got[1].SpotTradingEnabled)
	require.Greater(t, got[1].PolicyVersion, got[0].PolicyVersion)
	require.Empty(t, m.ProduceBlock(ctx).Events)
	_, exists := k.GetAssetPolicy(ctx, policy.AssetId)
	require.False(t, exists)
	commit()
	require.Len(t, m.ProduceBlock(ctx).Events, 2)
}
