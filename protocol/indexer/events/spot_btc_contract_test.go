package events

import "testing"

func TestSpotBTCSubtypesRegistered(t *testing.T) {
	want := []string{"spot_account", "spot_balance", "spot_transfer", "spot_order", "spot_fill", "spot_operation_skipped", "spot_asset_policy", "spot_market", "btc_address", "btc_deposit", "btc_withdrawal", "btc_bridge_summary"}
	seen := make(map[string]int)
	for _, subtype := range OnChainEventSubtypes {
		seen[subtype]++
	}
	for _, subtype := range want {
		if seen[subtype] != 1 {
			t.Errorf("subtype %s registered %d times, want exactly once", subtype, seen[subtype])
		}
	}
}
