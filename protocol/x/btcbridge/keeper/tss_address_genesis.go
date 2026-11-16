package keeper

import (
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

// The enclosing module genesis CacheContext commits legacy, TSS and derived
// state together. Public-root authentication runs after TSS genesis validation.
func (k Keeper) initDerivedAddressGenesis(ctx sdk.Context, g *types.RegistryGenesis) error {
	if g == nil || len(g.DerivedSnapshot) == 0 {
		return nil
	}
	ctx, write := ctx.CacheContext()

	store := newSDKStore(ctx, k.storeKey, false)
	if e := registry.ImportDerivedState(store, g.DerivedSnapshot); e != nil {
		return e
	}
	if e := registry.ValidateLegacyOwners(store, canonicalLegacyAccount); e != nil {
		return e
	}
	p, _, e := registry.AddressSettings(store)
	if e != nil {
		return e
	}
	if p.ChainID != ctx.ChainID() {
		return registry.ErrConflict
	}
	params, e := k.ModuleParams(ctx)
	if e != nil {
		return e
	}
	if p.Enabled && !params.Enabled {
		return types.ErrDisabled
	}
	root, e := k.loadAddressRoot(ctx, p.Root.WalletID, p.Root.RootID, false)
	if e != nil {
		return e
	}
	if e = registry.ValidateDerivedAddresses(store, root, meteredPublicAddressDeriver{ctx}); e != nil {
		return e
	}
	write()
	return nil
}
