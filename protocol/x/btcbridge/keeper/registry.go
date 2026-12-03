package keeper

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	errorsmod "cosmossdk.io/errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/headers"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/scriptpolicy"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (k Keeper) initRegistry(ctx sdk.Context, g *types.RegistryGenesis) error {
	cfg := types.DefaultRegistryConfig(ctx.ChainID())
	var data []byte
	if g != nil {
		cfg = g.Config
		data = g.Snapshot
	}
	c, e := cfg.Core(ctx.ChainID())
	if e != nil {
		return e
	}
	if e = registry.Init(newSDKStore(ctx, k.storeKey, false), c, data); e != nil {
		return e
	}
	return nil
}
func (k Keeper) exportRegistry(ctx sdk.Context) (*types.RegistryGenesis, error) {
	data, e := registry.Export(newSDKStore(ctx, k.storeKey, true))
	if e != nil {
		return nil, e
	}
	var x struct{ Config registry.Config }
	if e = json.Unmarshal(data, &x); e != nil {
		return nil, e
	}
	derived, e := registry.ExportDerivedState(newSDKStore(ctx, k.storeKey, true))
	if e != nil {
		return nil, e
	}
	return &types.RegistryGenesis{Config: types.RegistryConfigFromCore(x.Config), Snapshot: data, DerivedSnapshot: derived}, nil
}
func registryError(e error) error {
	if e == nil {
		return nil
	}
	target := types.ErrRegistryState
	switch {
	case errors.Is(e, registry.ErrDisabled):
		target = types.ErrDisabled
	case errors.Is(e, registry.ErrUnauthorized):
		target = types.ErrRegistryUnauthorized
	case errors.Is(e, registry.ErrEvidence):
		target = types.ErrGenerationEvidence
	case errors.Is(e, registry.ErrConflict):
		target = types.ErrBindingConflict
	case errors.Is(e, registry.ErrNotReady):
		target = types.ErrRecovery
	case errors.Is(e, registry.ErrDerivationBlocked):
		target = types.ErrAddressDerivationBlocked
	case errors.Is(e, registry.ErrCapacity):
		target = types.ErrRegistryCapacity
	}
	return errorsmod.Wrap(target, e.Error())
}
func blockPosition(ctx sdk.Context) registry.Block {
	return registry.Block{Height: uint64(ctx.BlockHeight()), Hash: ctx.HeaderHash()}
}
func (k Keeper) registryView(ctx sdk.Context, r registry.Result) (types.DepositAddressView, error) {
	out := types.DepositAddressView{Status: "NotRequested", RegistryVersion: r.Version}
	config, err := registry.Settings(newSDKStore(ctx, k.storeKey, true))
	if err != nil {
		return out, err
	}
	if config.ChainID != ctx.ChainID() {
		return out, types.ErrRegistryState
	}
	out.Network = config.Network
	out.BitcoinGenesis = config.Genesis
	out.NaxaChainId = config.ChainID
	out.ScanAnchor = types.HeaderTip{Height: config.ScanAnchor.Height, Hash: config.ScanAnchor.Hash}
	if r.Record == nil {
		return out, nil
	}
	v := r.Record
	out.Status = "Requested"
	out.Recipient = v.Entry.Recipient
	out.RequestId = v.RequestID
	out.DerivationReference = v.Entry.DerivationReference
	out.RequestedHeight = v.RequestedAt.Height
	out.RequestedBlockId = v.RequestedAt.Hash
	if v.Registration == nil {
		return out, nil
	}
	reg := v.Registration
	out.Status = "Registered"
	out.RegistrationId = reg.ID
	out.Script = v.Entry.Script
	out.CustodyKeyId = v.Entry.CustodyKeyID
	out.GenerationReference = v.Entry.GenerationReference
	out.InitialKeyEpoch = v.Entry.KeyEpoch
	out.GenerationRuleVersion = v.Entry.RuleVersion
	out.RegisteredHeight = reg.RegisteredAt.Height
	out.RegisteredBlockId = reg.RegisteredAt.Hash
	out.ScanStartBlock = types.HeaderTip{Height: reg.ScanStartBlock.Height, Hash: reg.ScanStartBlock.Hash}
	state, err := k.Status(ctx)
	if err != nil {
		return out, err
	}
	params, err := k.ModuleParams(ctx)
	if err != nil {
		return out, err
	}
	out.DisplayAddress, err = scriptpolicy.EncodeAddress(v.Entry.Script, config.Network)
	if err != nil {
		return out, err
	}
	out.HeadReady = config.Enabled && params.Enabled && state.Ready
	return out, nil
}
func emitRegistry(ctx sdk.Context, kind string, r registry.Result) {
	ctx.EventManager().EmitEvent(sdk.NewEvent(kind, sdk.NewAttribute("recipient", r.Record.Entry.Recipient), sdk.NewAttribute("request_id", strconv.FormatUint(r.Record.RequestID, 10)), sdk.NewAttribute("registry_version", strconv.FormatUint(r.Version, 10))))
}
func (m msgServer) RequestDepositAddress(goCtx context.Context, msg *types.MsgRequestDepositAddress) (*types.MsgRequestDepositAddressResponse, error) {
	ctx := sdk.UnwrapSDKContext(goCtx)
	cache, write := ctx.CacheContext()
	response, err := m.requestDepositAddress(cache, msg)
	if err != nil {
		return nil, err
	}
	if m.businessSubaccounts != nil {
		if _, _, err = m.businessSubaccounts.EnsureSpotSubaccount(cache, msg.Sender); err != nil {
			return nil, err
		}
		if _, _, err = m.businessSubaccounts.EnsureDefaultPerpetualSubaccount(cache, msg.Sender); err != nil {
			return nil, err
		}
	}
	write()
	return response, nil
}

func (m msgServer) requestDepositAddress(ctx sdk.Context, msg *types.MsgRequestDepositAddress) (*types.MsgRequestDepositAddressResponse, error) {
	if msg == nil {
		return nil, types.ErrGenerationEvidence
	}
	if e := msg.ValidateBasic(); e != nil {
		return nil, e
	}
	p, e := m.ModuleParams(ctx)
	if e != nil {
		return nil, registryError(e)
	}
	if !p.Enabled {
		return nil, types.ErrDisabled
	}
	configured, e := registry.HasAddressPolicy(newSDKStore(ctx, m.storeKey, true))
	if e != nil {
		return nil, registryError(e)
	}
	if configured {
		return m.requestDerivedAddress(ctx, msg)
	}
	cache, write := ctx.CacheContext()
	r, e := registry.Request(newSDKStore(cache, m.storeKey, false), ctx.ChainID(), msg.Sender, blockPosition(ctx))
	if e != nil {
		return nil, registryError(e)
	}
	v, e := m.registryView(cache, r)
	if e != nil {
		return nil, registryError(e)
	}
	if r.Created {
		emitRegistry(cache, "address_requested", r)
		m.emitBTCAddress(cache, v)
	}
	write()
	return &types.MsgRequestDepositAddressResponse{Address: v, Created: r.Created}, nil
}
func (m msgServer) FinalizeDepositAddress(goCtx context.Context, msg *types.MsgFinalizeDepositAddress) (*types.MsgFinalizeDepositAddressResponse, error) {
	if msg == nil {
		return nil, types.ErrGenerationEvidence
	}
	if e := msg.ValidateBasic(); e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	p, e := m.ModuleParams(ctx)
	if e != nil {
		return nil, registryError(e)
	}
	var point *registry.Point
	var revision uint64
	ready := false
	if s, e := m.Status(ctx); e == nil {
		if p.Enabled && s.Ready {
			selected, err := m.selectDepositScanStart(ctx, registry.Point{Height: uint32(s.Tip.Height), Hash: s.Tip.Hash[:]})
			if err != nil {
				return nil, registryError(err)
			}
			point = &selected
		}
		revision = s.Tip.Revision
		ready = p.Enabled && s.Ready
	}
	cache, write := ctx.CacheContext()
	r, e := registry.Finalize(newSDKStore(cache, m.storeKey, false), ctx.ChainID(), msg.Sender, msg.RequestId, msg.Evidence.Core(), blockPosition(ctx), point, revision, ready)
	if e != nil {
		return nil, registryError(e)
	}
	configured, e := registry.HasAddressPolicy(newSDKStore(cache, m.storeKey, true))
	if e != nil {
		return nil, e
	}
	if configured {
		if e = registry.SyncLegacyRegistry(newSDKStore(cache, m.storeKey, false), revision); e != nil {
			return nil, registryError(e)
		}
	}
	v, e := m.registryView(cache, r)
	if e != nil {
		return nil, registryError(e)
	}
	if r.Created {
		emitRegistry(cache, "address_registered", r)
		m.emitBTCAddress(cache, v)
	}
	write()
	return &types.MsgFinalizeDepositAddressResponse{Address: v, Created: r.Created}, nil
}
func (q queryServer) DepositAddress(goCtx context.Context, req *types.QueryDepositAddressRequest) (*types.QueryDepositAddressResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "nil request")
	}
	if _, e := sdk.AccAddressFromBech32(req.Recipient); e != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid recipient")
	}
	if req.Network != "" && req.Network != "regtest" {
		return nil, status.Error(codes.InvalidArgument, "wrong network")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	queryOwner := req.Recipient
	configured, err := registry.HasAddressPolicy(newSDKStore(ctx, q.storeKey, true))
	if err != nil {
		return nil, err
	}
	if configured {
		owner, _ := sdk.AccAddressFromBech32(req.Recipient)
		entry, found, err := registry.LegacyEntryForOwner(newSDKStore(ctx, q.storeKey, true), owner)
		if err != nil {
			return nil, err
		}
		if found {
			queryOwner = entry.Recipient
		}
	}
	r, e := registry.Get(newSDKStore(ctx, q.storeKey, true), queryOwner)
	if e != nil {
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	if r.Record == nil {
		configured, err := registry.HasAddressPolicy(newSDKStore(ctx, q.storeKey, true))
		if err != nil {
			return nil, err
		}
		if configured {
			owner, _ := sdk.AccAddressFromBech32(req.Recipient)
			b, err := registry.GetDerived(newSDKStore(ctx, q.storeKey, true), owner)
			if err != nil {
				return nil, err
			}
			v, err := q.derivedAddressView(ctx, b)
			if err != nil {
				return nil, err
			}
			return &types.QueryDepositAddressResponse{Address: v}, nil
		}
	}
	v, e := q.registryView(ctx, r)
	if e != nil {
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	return &types.QueryDepositAddressResponse{Address: v}, nil
}
func (q queryServer) LookupScript(goCtx context.Context, req *types.QueryLookupScriptRequest) (*types.QueryLookupScriptResponse, error) {
	if req == nil || scriptpolicy.ValidateControlledScript(req.Script) != nil || (req.Network != "" && req.Network != "regtest") {
		return nil, status.Error(codes.InvalidArgument, "invalid script/network")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	if len(req.Script) == 34 {
		if req.Snapshot != nil {
			return nil, status.Error(codes.InvalidArgument, "P2TR lookup cannot use a legacy snapshot reference")
		}
		configured, e := registry.HasAddressPolicy(newSDKStore(ctx, q.storeKey, true))
		if e != nil {
			return nil, e
		}
		if !configured {
			return nil, types.ErrAddressPolicy
		}
		b, e := registry.LookupDerived(newSDKStore(ctx, q.storeKey, true), req.Script)
		if e != nil {
			return nil, e
		}
		v, e := q.derivedAddressView(ctx, b)
		if e != nil {
			return nil, e
		}
		if b == nil {
			v.Status = "NotRegistered"
		}
		return &types.QueryLookupScriptResponse{Address: v}, nil
	}
	if req.Snapshot != nil {
		return q.lookupSnapshot(ctx, req)
	}
	r, e := registry.Lookup(newSDKStore(ctx, q.storeKey, true), req.Script)
	if e != nil {
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	v, e := q.registryView(ctx, r)
	if e != nil {
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	if r.Record == nil {
		v.Status = "NotRegistered"
	}
	return &types.QueryLookupScriptResponse{Address: v}, nil
}
func (k Keeper) reconcileRegistry(ctx sdk.Context, c *headers.Chain) error {
	if ctx.KVStore(k.storeKey).Get(moduleParamsKey) == nil {
		return nil
	}
	configured, err := registry.HasAddressPolicy(newSDKStore(ctx, k.storeKey, true))
	if err != nil {
		return err
	}
	if configured {
		return registry.SyncLegacyRegistry(newSDKStore(ctx, k.storeKey, false), c.Tip().Revision)
	}
	return nil
}
