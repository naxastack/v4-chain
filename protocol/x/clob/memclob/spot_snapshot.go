package memclob

import (
	"fmt"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/clob/types"
	"sort"
	"time"
)

// GetBoundedOrderbookSnapshot runs only on the memclob owner, never in a background reader.
func (m *MemClobPriceTimePriority) GetBoundedOrderbookSnapshot(ctx sdk.Context, id types.ClobPairId, maxOrders, maxBytes int, budget time.Duration) (*types.OffchainUpdates, error) {
	if maxOrders < 1 || maxBytes < 1 || budget <= 0 {
		return nil, fmt.Errorf("invalid snapshot budget")
	}
	deadline := time.Now().Add(budget)
	out := types.NewOffchainUpdates()
	ob, exists := m.orderbooks[id]
	if !exists {
		return out, nil
	}
	if len(ob.orderIdToLevelOrder) > maxOrders {
		return nil, fmt.Errorf("snapshot order limit")
	}
	ids := make([]types.OrderId, 0, len(ob.orderIdToLevelOrder))
	for id := range ob.orderIdToLevelOrder {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	size := 0
	for _, orderID := range ids {
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("snapshot time limit")
		}
		updates := m.GetOrderbookUpdatesForOrderPlacement(ctx, ob.orderIdToLevelOrder[orderID].Value.Order)
		for _, u := range updates.Messages {
			size += len(u.Message.Value) + len(u.Message.Key) + 256
			if size > maxBytes {
				return nil, fmt.Errorf("snapshot byte limit")
			}
		}
		out.Append(updates)
	}
	if time.Now().After(deadline) {
		return nil, fmt.Errorf("snapshot time limit")
	}
	return out, nil
}
