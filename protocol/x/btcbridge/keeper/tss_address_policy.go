package keeper

import (
	"bytes"
	"context"
	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

// LoadActiveAddressRoot authenticates public state only. No process-local SDK
// result or private key store is an authority for allocating deposit addresses.
func (k Keeper) LoadActiveAddressRoot(ctx sdk.Context, wallet, rootID []byte) (registry.AddressRoot, error) {
	return k.loadAddressRoot(ctx, wallet, rootID, true)
}
func (k Keeper) loadAddressRoot(ctx sdk.Context, wallet, rootID []byte, idle bool) (registry.AddressRoot, error) {
	var out registry.AddressRoot
	c, ok, e := k.CurrentTSSCommittee(ctx, wallet)
	if e != nil {
		return out, e
	}
	if !ok || c.Status != "Active" || !bytes.Equal(c.RootId, rootID) {
		return out, registry.ErrNotReady
	}
	if idle {
		if _, pending, e := k.PendingTSSCommittee(ctx, wallet); e != nil {
			return out, e
		} else if pending {
			return out, registry.ErrNotReady
		}
		if len(ctx.KVStore(k.storeKey).Get(append([]byte("btc/tss/v1/active-task/"), wallet...))) != 0 {
			return out, registry.ErrNotReady
		}
	}
	raw := ctx.KVStore(k.storeKey).Get(publicContextKey(wallet))
	var p maintenance.PublicContext
	if e = maintenance.Decode(raw, &p, 65536); e != nil {
		return out, e
	}
	ctx.GasMeter().ConsumeGas(100000, "bounded TSS public address root validation")
	if _, e = maintenance.Digest(p); e != nil {
		return out, e
	}
	if !bytes.Equal(p.RootID[:], rootID) || p.NetworkID != TSSNetworkID(ctx.ChainID(), c.BitcoinGenesis, wallet) || p.Epoch != c.Epoch || uint32(p.Required) != c.RequiredSigners || len(p.Committee.Members) != len(c.Members) {
		return out, registry.ErrConflict
	}
	for i, m := range c.Members {
		n := p.Committee.Members[i]
		if n.NodeID != m.NodeId || uint32(n.Slot) != m.Slot || n.PeerID != m.PeerId || !bytes.Equal(n.IdentityPublic[:], m.IdentityPublic) || !bytes.Equal(n.DKGAuthPublic, m.DkgAuthPublic) || len(n.Addresses) != len(m.Addresses) {
			return out, registry.ErrConflict
		}
		for j, a := range n.Addresses {
			if a != m.Addresses[j] {
				return out, registry.ErrConflict
			}
		}
	}
	out = registry.AddressRoot{WalletID: bytes.Clone(wallet), RootID: bytes.Clone(p.RootID[:]), Point: bytes.Clone(p.RootPoint[:]), ChainCode: bytes.Clone(p.ChainCode[:]), Epoch: p.Epoch}
	return out, nil
}

// ConfigureTSSAddressPolicy is governance-only. Point and chain code are read
// from the already activated public certificate, never supplied by the message.
func (k Keeper) ConfigureTSSAddressPolicy(ctx sdk.Context, m types.MsgConfigureTSSAddressPolicy) (uint64, error) {
	if k.tssAuthority == "" || m.Authority != k.tssAuthority {
		return 0, types.ErrRegistryUnauthorized
	}
	if e := m.ValidateBasic(); e != nil {
		return 0, e
	}
	cache, write := ctx.CacheContext()
	store := newSDKStore(cache, k.storeKey, false)
	configured, e := registry.HasAddressPolicy(store)
	if e != nil {
		return 0, e
	}
	if m.Enabled {
		params, e := k.ModuleParams(cache)
		if e != nil {
			return 0, e
		}
		if !params.Enabled {
			return 0, types.ErrDisabled
		}
	}

	root, e := k.loadAddressRoot(cache, m.WalletId, m.RootId, m.Enabled)
	if e != nil {
		return 0, registryError(e)
	}
	c, ok, e := k.CurrentTSSCommittee(cache, m.WalletId)
	if e != nil || !ok {
		return 0, types.ErrAddressPolicy
	}
	policy := registry.AddressPolicy{Format: 2, ChainID: ctx.ChainID(), Network: "regtest", Genesis: c.BitcoinGenesis, Root: root, GenerationRule: m.GenerationRule, Branch: m.Branch, Enabled: m.Enabled}
	if e = registry.ConfigureAddressPolicy(store, policy, m.ExpectedPolicyVersion); e != nil {
		return 0, registryError(e)
	}
	if !configured {
		if e = registry.MigrateApprovedLegacy(store, canonicalLegacyAccount); e != nil {
			return 0, errorsmod.Wrap(types.ErrAddressRegistryMigration, e.Error())
		}
	}
	write()
	return m.ExpectedPolicyVersion + 1, nil
}
func (s msgServer) ConfigureTSSAddressPolicy(goCtx context.Context, m *types.MsgConfigureTSSAddressPolicy) (*types.MsgConfigureTSSAddressPolicyResponse, error) {
	if m == nil {
		return nil, types.ErrAddressPolicy
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	version, e := s.Keeper.ConfigureTSSAddressPolicy(ctx, *m)
	if e != nil {
		return nil, e
	}
	ctx.EventManager().EmitEvent(sdk.NewEvent("tss_address_policy_configured"))
	return &types.MsgConfigureTSSAddressPolicyResponse{PolicyVersion: version}, nil
}
func (q queryServer) TSSAddressPolicy(goCtx context.Context, req *types.QueryTSSAddressPolicyRequest) (*types.QueryTSSAddressPolicyResponse, error) {
	if req == nil {
		return nil, types.ErrAddressPolicy
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	store := newSDKStore(ctx, q.storeKey, true)
	configured, e := registry.HasAddressPolicy(store)
	if e != nil {
		return nil, e
	}
	out := &types.QueryTSSAddressPolicyResponse{Configured: configured}
	if !configured {
		return out, nil
	}
	p, version, e := registry.AddressSettings(store)
	if e != nil {
		return nil, e
	}
	if p.ChainID != ctx.ChainID() {
		return nil, registry.ErrConflict
	}
	m, e := registry.CaptureManifestV2(store)
	if e != nil {
		return nil, e
	}
	out.Policy = &types.TSSAddressPolicyView{RegistryFormat: p.Format, PolicyVersion: version, NaxaChainId: p.ChainID, Network: p.Network, BitcoinGenesis: p.Genesis, WalletId: p.Root.WalletID, RootId: p.Root.RootID, RootPoint: p.Root.Point, ChainCode: p.Root.ChainCode, GenerationRule: p.GenerationRule, Branch: p.Branch, Enabled: p.Enabled, ConfiguredKeyEpoch: p.Root.Epoch, AddressCapacity: uint64(registry.MaxDerivedAllocations)}
	out.Paused = m.Paused
	out.Revision = m.Revision
	out.SafetyStateVersion = m.SafetyStateVersion
	return out, nil
}
