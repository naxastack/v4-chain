package keeper

import (
	"context"
	"errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"io"
)

// ExportAddressAudit reads one pinned SDK view and exports public address rows only.
func (k Keeper) ExportAddressAudit(ctx sdk.Context, callCtx context.Context, w io.Writer) error {
	store := newSDKStore(ctx, k.storeKey, true)
	configured, err := registry.HasAddressPolicy(store)
	if err != nil {
		return err
	}
	if !configured {
		return errors.New("derived BTC address policy is not configured")
	}
	return registry.ExportDerivedStateTo(callCtx, store, w)
}
