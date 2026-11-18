package keeper

import (
	"context"
	"encoding/hex"
	"fmt"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/scriptpolicy"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

type meteredPublicAddressDeriver struct{ ctx sdk.Context }

func (d meteredPublicAddressDeriver) Derive(r registry.AddressRoot, path []uint32) ([]byte, error) {
	d.ctx.GasMeter().ConsumeGas(50000, "bounded public Bitcoin address derivation")
	return (TSSPublicAddressDeriver{}).Derive(r, path)
}
func (k Keeper) derivedAddressView(ctx sdk.Context, b *registry.DerivedBinding) (types.DepositAddressView, error) {
	store := newSDKStore(ctx, k.storeKey, true)
	p, _, e := registry.AddressSettings(store)
	if e != nil {
		return types.DepositAddressView{}, e
	}
	if p.ChainID != ctx.ChainID() {
		return types.DepositAddressView{}, registry.ErrConflict
	}
	m, e := registry.CaptureManifestV2(store)
	if e != nil {
		return types.DepositAddressView{}, e
	}
	out := types.DepositAddressView{Status: "NotRequested", RegistryFormat: 2, RegistryVersion: m.RegistrationCount, Network: p.Network, BitcoinGenesis: p.Genesis, NaxaChainId: p.ChainID, ScanAnchor: types.HeaderTip{Hash: p.Genesis}}
	if b == nil {
		return out, nil
	}
	out.Status = "Requested"
	out.Recipient = sdk.AccAddress(b.Recipient).String()
	out.RequestId = b.RequestID
	out.AllocationIndex = b.AllocationIndex
	out.DerivationPath = append([]uint32(nil), b.Path...)
	out.WalletId = b.WalletID
	out.RootId = b.RootID
	out.RootBindingDigest = b.RootBindingDigest
	out.DerivationReference = fmt.Sprintf("%d/%d", b.Path[0], b.Path[1])
	out.RequestedHeight = b.RequestedAt.Height
	out.RequestedBlockId = b.RequestedAt.Hash
	if b.Registration == nil {
		return out, nil
	}
	r := b.Registration
	out.Status = "Registered"
	out.Script = b.Script
	out.DisplayAddress, e = scriptpolicy.EncodeAddress(b.Script, b.Network)
	if e != nil {
		return out, e
	}
	out.CustodyKeyId = hex.EncodeToString(b.RootID)
	out.GenerationReference = hex.EncodeToString(b.RootBindingDigest)
	out.InitialKeyEpoch = b.InitialKeyEpoch
	out.GenerationRuleVersion = b.GenerationRule
	out.RegistrationId = r.ID
	out.RegisteredHeight = r.RegisteredAt.Height
	out.RegisteredBlockId = r.RegisteredAt.Hash
	out.ScanStartBlock = types.HeaderTip{Height: r.ScanStartBlock.Height, Hash: r.ScanStartBlock.Hash}
	params, e := k.ModuleParams(ctx)
	if e != nil {
		return out, e
	}
	state, e := k.Status(ctx)
	if e != nil {
		return out, e
	}
	out.HeadReady = params.Enabled && p.Enabled && !m.Paused && state.Ready
	// Issuance readiness is deliberately not inferred from address/root readiness.
	return out, nil
}
func (k Keeper) requestDerivedAddress(ctx sdk.Context, msg *types.MsgRequestDepositAddress) (*types.MsgRequestDepositAddressResponse, error) {
	owner, e := sdk.AccAddressFromBech32(msg.Sender)
	if e != nil {
		return nil, e
	}
	cache, write := ctx.CacheContext()
	store := newSDKStore(cache, k.storeKey, false)
	originalOwner := owner.String()
	approved, hasLegacy, e := registry.LegacyEntryForOwner(store, owner)
	if e != nil {
		return nil, e
	}
	if hasLegacy {
		originalOwner = approved.Recipient
	}
	old, e := registry.Get(store, originalOwner)
	if e != nil {
		return nil, e
	}
	if old.Record != nil {
		v, e := k.registryView(cache, old)
		return &types.MsgRequestDepositAddressResponse{Address: v}, e
	}
	if hasLegacy {
		requested, e := registry.Request(store, ctx.ChainID(), originalOwner, blockPosition(ctx))
		if e != nil {
			return nil, registryError(e)
		}
		view, e := k.registryView(cache, requested)
		if e != nil {
			return nil, e
		}
		if requested.Created {
			emitRegistry(cache, "address_requested", requested)
			k.emitBTCAddress(cache, view)
		}
		write()
		return &types.MsgRequestDepositAddressResponse{Address: view, Created: requested.Created}, nil
	}
	existing, e := registry.GetDerived(store, owner)
	if e != nil {
		return nil, e
	}
	if existing != nil {
		v, e := k.derivedAddressView(cache, existing)
		return &types.MsgRequestDepositAddressResponse{Address: v}, e
	}
	p, _, e := registry.AddressSettings(store)
	if e != nil {
		return nil, e
	}
	root, e := k.LoadActiveAddressRoot(cache, p.Root.WalletID, p.Root.RootID)
	if e != nil {
		return nil, registryError(e)
	}
	b, e := registry.RequestDerived(store, ctx.ChainID(), owner, blockPosition(ctx), root, meteredPublicAddressDeriver{cache})
	if e != nil {
		return nil, registryError(e)
	}
	state, e := k.Status(cache)
	if e != nil {
		return nil, e
	}
	if state.Ready && state.Tip.Revision > 0 {
		head, scanErr := k.selectDepositScanStart(cache, registry.Point{Height: uint32(state.Tip.Height), Hash: state.Tip.Hash[:]})
		if scanErr != nil {
			return nil, registryError(scanErr)
		}
		b, e = registry.FinalizeDerived(store, ctx.ChainID(), owner, b.RequestID, blockPosition(ctx), root, meteredPublicAddressDeriver{cache}, &head, state.Tip.Revision, true)
		if e != nil {
			return nil, registryError(e)
		}
	}
	v, e := k.derivedAddressView(cache, b)
	if e != nil {
		return nil, e
	}
	k.emitBTCAddress(cache, v)
	cache.EventManager().EmitEvent(sdk.NewEvent("derived_address_requested", sdk.NewAttribute("recipient", owner.String())))
	write()
	return &types.MsgRequestDepositAddressResponse{Address: v, Created: true}, nil
}
func (s msgServer) FinalizeDerivedDepositAddress(goCtx context.Context, msg *types.MsgFinalizeDerivedDepositAddress) (*types.MsgFinalizeDerivedDepositAddressResponse, error) {
	if msg == nil {
		return nil, types.ErrGenerationEvidence
	}
	if e := msg.ValidateBasic(); e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	params, e := s.ModuleParams(ctx)
	if e != nil {
		return nil, e
	}
	if !params.Enabled {
		return nil, types.ErrDisabled
	}
	cache, write := ctx.CacheContext()
	store := newSDKStore(cache, s.storeKey, false)
	owner, _ := sdk.AccAddressFromBech32(msg.Recipient)
	b, e := registry.GetDerived(store, owner)
	if e != nil {
		return nil, e
	}
	if b == nil || b.RequestID != msg.RequestId {
		return nil, types.ErrGenerationEvidence
	}
	if b.Registration != nil {
		v, e := s.derivedAddressView(cache, b)
		return &types.MsgFinalizeDerivedDepositAddressResponse{Address: v}, e
	}
	p, _, e := registry.AddressSettings(store)
	if e != nil {
		return nil, e
	}
	root, e := s.LoadActiveAddressRoot(cache, p.Root.WalletID, p.Root.RootID)
	if e != nil {
		return nil, registryError(e)
	}
	state, e := s.Status(cache)
	if e != nil {
		return nil, e
	}
	if !state.Ready || state.Tip.Revision == 0 {
		return nil, registryError(registry.ErrNotReady)
	}
	head, scanErr := s.selectDepositScanStart(cache, registry.Point{Height: uint32(state.Tip.Height), Hash: state.Tip.Hash[:]})
	if scanErr != nil {
		return nil, registryError(scanErr)
	}
	b, e = registry.FinalizeDerived(store, ctx.ChainID(), owner, b.RequestID, blockPosition(ctx), root, meteredPublicAddressDeriver{cache}, &head, state.Tip.Revision, state.Ready && state.Tip.Revision > 0)
	if e != nil {
		return nil, registryError(e)
	}
	v, e := s.derivedAddressView(cache, b)
	if e != nil {
		return nil, e
	}
	s.emitBTCAddress(cache, v)
	cache.EventManager().EmitEvent(sdk.NewEvent("derived_address_registered", sdk.NewAttribute("recipient", owner.String())))
	write()
	return &types.MsgFinalizeDerivedDepositAddressResponse{Address: v, Created: true}, nil
}
