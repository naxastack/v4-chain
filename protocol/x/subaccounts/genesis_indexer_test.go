package subaccounts_test

import (
	"github.com/cosmos/gogoproto/proto"
	spot "github.com/dydxprotocol/v4-chain/protocol/indexer/spot/v1"
	keepertest "github.com/dydxprotocol/v4-chain/protocol/testutil/keeper"
	testutil "github.com/dydxprotocol/v4-chain/protocol/testutil/util"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"github.com/stretchr/testify/require"
	"math/big"
	"testing"
)

func TestBusinessGenesisPublishesTypesBeforeBalancesWithoutPerpetualUpdates(t *testing.T) {
	ctx, k, _, _, _, _, _, _, _, _, _ := keepertest.SubaccountsKeepers(t, true)
	ctx = ctx.WithBlockHeight(0)
	id := types.SubaccountId{Owner: "owner", Number: 1}
	g := types.GenesisState{Subaccounts: []types.Subaccount{{Id: &id, AccountType: types.AccountType_ACCOUNT_TYPE_SPOT, AssetPositions: testutil.CreateUsdcAssetPositions(big.NewInt(1000))}}, TypedSubaccounts: []types.TypedSubaccount{{Owner: id.Owner, AccountType: types.AccountType_ACCOUNT_TYPE_SPOT, SubaccountId: &id}}, SpotOrderEpochs: []types.SpotOrderEpoch{{SubaccountId: &id, AssetId: 0, Epoch: 9}}}
	subaccounts.InitGenesis(ctx, *k, g)
	events := k.GetIndexerEventManager().ProduceBlock(ctx).Events
	require.Len(t, events, 2)
	require.Equal(t, "spot_account", events[0].Subtype)
	require.Equal(t, "spot_balance", events[1].Subtype)
	var balance spot.BusinessBalanceEventV1
	require.NoError(t, proto.Unmarshal(events[1].DataBytes, &balance))
	require.Equal(t, "1000", balance.TotalQuantums)
	require.EqualValues(t, 9, balance.OrderEpoch)
}
