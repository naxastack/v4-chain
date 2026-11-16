package types

import sdk "github.com/cosmos/cosmos-sdk/types"

type settlementBurnKey struct{}

// ContextWithSettlementBurn marks one cache as allowed to burn exactly n satoshis.
func ContextWithSettlementBurn(ctx sdk.Context, n uint64) sdk.Context {
	return ctx.WithValue(settlementBurnKey{}, n)
}
func SettlementBurnAmount(ctx sdk.Context) (uint64, bool) {
	n, ok := ctx.Value(settlementBurnKey{}).(uint64)
	return n, ok && n > 0
}
