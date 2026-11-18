package memclob

import (
	"github.com/dydxprotocol/v4-chain/protocol/mocks"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	sdktest "github.com/dydxprotocol/v4-chain/protocol/testutil/sdk"
	"github.com/dydxprotocol/v4-chain/protocol/x/clob/types"
	satypes "github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestSpotSnapshotBounded(t *testing.T) {
	ctx, _, _ := sdktest.NewSdkContextWithMultistore()
	k := &mocks.MemClobKeeper{}
	k.On("GetOrderFillAmount", mock.Anything, mock.Anything).Return(false, satypes.BaseQuantums(0), uint32(0))
	k.On("SendOrderbookUpdates", mock.Anything, mock.Anything).Return()
	m := NewMemClobPriceTimePriority(false)
	m.SetClobKeeper(k)
	m.CreateOrderbook(constants.ClobPair_Btc)
	for _, o := range []types.Order{constants.Order_Alice_Num0_Id1_Clob0_Buy15_Price10_GTB18_PO, constants.Order_Alice_Num0_Id0_Clob0_Buy10_Price10_GTB16} {
		m.mustAddOrderToOrderbook(ctx, o, false)
	}
	for _, limits := range [][2]int{{1, 1 << 20}, {10, 1}, {0, 1000}} {
		updates, err := m.GetBoundedOrderbookSnapshot(ctx, constants.ClobPair_Btc.GetClobPairId(), limits[0], limits[1], time.Second)
		require.Error(t, err)
		require.Nil(t, updates)
	}
	partial, err := m.GetBoundedOrderbookSnapshot(ctx, constants.ClobPair_Btc.GetClobPairId(), 10, 1<<20, time.Nanosecond)
	require.Error(t, err)
	require.Nil(t, partial)
	updates, err := m.GetBoundedOrderbookSnapshot(ctx, constants.ClobPair_Btc.GetClobPairId(), 10, 1<<20, time.Second)
	require.NoError(t, err)
	require.Len(t, updates.Messages, 4)
}
