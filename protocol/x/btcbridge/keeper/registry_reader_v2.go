package keeper

import (
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/scriptpolicy"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

// committedRegistryReader owns no process cache or RPC handle. Every lookup uses
// the exact SDK context and accepted header view of this transaction/query.
type committedRegistryReader struct {
	keeper        Keeper
	ctx           sdk.Context
	headers       evidenceHeaderView
	manifest      registry.RegistryManifestV2
	legacyEnabled bool
}

func (k Keeper) committedRegistry(ctx sdk.Context, h evidenceHeaderView) (classification.RegistryReader, error) {
	store := newSDKStore(ctx, k.storeKey, true)
	configured, e := registry.HasAddressPolicy(store)
	if e != nil {
		return nil, e
	}
	if !configured {
		s, e := k.registryClassificationSnapshot(ctx, h)
		if e != nil {
			return nil, e
		}
		return classification.SliceReader{Snapshot: s}, nil
	}
	p, _, e := registry.AddressSettings(store)
	if e != nil {
		return nil, e
	}
	if p.ChainID != ctx.ChainID() {
		return nil, types.ErrRegistryState
	}
	m, e := registry.CaptureManifestV2(store)
	if e != nil {
		return nil, e
	}
	legacy, e := registry.Settings(store)
	if e != nil {
		return nil, e
	}
	return committedRegistryReader{keeper: k, ctx: ctx, headers: h, manifest: m, legacyEnabled: legacy.Enabled}, nil
}
func (r committedRegistryReader) Complete() (bool, error) {
	if r.manifest.Paused {
		return false, types.ErrCreditUnavailable
	}
	return true, nil
}
func (r committedRegistryReader) Controlled(script []byte) (bool, error) {
	if scriptpolicy.ValidateControlledScript(script) != nil {
		return false, nil
	}
	return registry.ControlledDerived(newSDKStore(r.ctx, r.keeper.storeKey, true), script)
}
func (r committedRegistryReader) Lookup(script []byte) (classification.Binding, bool, error) {
	var out classification.Binding
	if scriptpolicy.ValidateControlledScript(script) != nil {
		return out, false, nil
	}
	var registration *registry.Registration
	store := newSDKStore(r.ctx, r.keeper.storeKey, true)
	if len(script) == 34 {
		b, e := registry.LookupDerived(store, script)
		if e != nil {
			return out, false, e
		}
		if b == nil {
			return out, false, nil
		}
		out.Script = b.Script
		out.Recipient = sdk.AccAddress(b.Recipient).String()
		out.Registered = true
		registration = b.Registration
	} else {
		b, e := registry.LookupLegacyProjection(store, script)
		if e != nil {
			return out, false, e
		}
		if b == nil {
			return out, false, nil
		}
		out.Script = b.Record.Entry.Script
		out.Recipient = sdk.AccAddress(b.Owner).String()
		out.Registered = r.legacyEnabled
		registration = b.Record.Registration
	}
	if registration == nil {
		return out, false, types.ErrRegistryState
	}
	return out, true, nil
}
func canonicalLegacyAccount(owner string) ([]byte, error) {
	address, e := sdk.AccAddressFromBech32(owner)
	if e != nil {
		return nil, e
	}
	return []byte(address), nil
}
