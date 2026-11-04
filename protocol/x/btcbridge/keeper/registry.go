package keeper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"

	errorsmod "cosmossdk.io/errors"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/headers"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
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
	records, e := registry.Records(newSDKStore(ctx, k.storeKey, true))
	if e != nil {
		return e
	}
	s, e := k.Status(ctx)
	if e != nil {
		return e
	}
	for _, v := range records {
		if r := v.Registration; r != nil {
			var h chainhash.Hash
			copy(h[:], r.Checkpoint.Hash)
			info, e := k.Header(ctx, h)
			if e != nil || uint32(info.Height) != r.Checkpoint.Height || (!r.Disputed && !info.Canonical) || r.HeaderRevision > s.Tip.Revision {
				return types.ErrRegistryState
			}
		}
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
	return &types.RegistryGenesis{Config: types.RegistryConfigFromCore(x.Config), Snapshot: data}, nil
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
	out.ActivationCheckpoint = types.HeaderTip{Height: reg.Checkpoint.Height, Hash: reg.Checkpoint.Hash, Revision: reg.HeaderRevision}
	out.ActivationDisputed = reg.Disputed
	addr, e := btcutil.NewAddressWitnessPubKeyHash(v.Entry.Script[2:], &chaincfg.RegressionNetParams)
	if e != nil {
		return out, e
	}
	out.DisplayAddress = addr.EncodeAddress()
	p, e := k.ModuleParams(ctx)
	if e == nil {
		s, e := k.Status(ctx)
		out.HeadReady = e == nil && config.Enabled && p.Enabled && s.Ready && !reg.Disputed
	}
	if reg.Disputed {
		out.Status = "ActivationDisputed"
	}
	return out, nil
}
func emitRegistry(ctx sdk.Context, kind string, r registry.Result) {
	ctx.EventManager().EmitEvent(sdk.NewEvent(kind, sdk.NewAttribute("recipient", r.Record.Entry.Recipient), sdk.NewAttribute("request_id", strconv.FormatUint(r.Record.RequestID, 10)), sdk.NewAttribute("registry_version", strconv.FormatUint(r.Version, 10))))
}
func (m msgServer) RequestDepositAddress(goCtx context.Context, msg *types.MsgRequestDepositAddress) (*types.MsgRequestDepositAddressResponse, error) {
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
	if !p.Enabled {
		return nil, types.ErrDisabled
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
		point = &registry.Point{Height: uint32(s.Tip.Height), Hash: s.Tip.Hash[:]}
		revision = s.Tip.Revision
		ready = p.Enabled && s.Ready
	}
	cache, write := ctx.CacheContext()
	r, e := registry.Finalize(newSDKStore(cache, m.storeKey, false), ctx.ChainID(), msg.Sender, msg.RequestId, msg.Evidence.Core(), blockPosition(ctx), point, revision, ready)
	if e != nil {
		return nil, registryError(e)
	}
	v, e := m.registryView(cache, r)
	if e != nil {
		return nil, registryError(e)
	}
	if r.Created {
		emitRegistry(cache, "address_registered", r)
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
	r, e := registry.Get(newSDKStore(ctx, q.storeKey, true), req.Recipient)
	if e != nil {
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	v, e := q.registryView(ctx, r)
	if e != nil {
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	return &types.QueryDepositAddressResponse{Address: v}, nil
}
func (q queryServer) LookupScript(goCtx context.Context, req *types.QueryLookupScriptRequest) (*types.QueryLookupScriptResponse, error) {
	if req == nil || len(req.Script) != 22 || !bytes.Equal(req.Script[:2], []byte{0, 20}) || (req.Network != "" && req.Network != "regtest") {
		return nil, status.Error(codes.InvalidArgument, "invalid script/network")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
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
	// Internal header-only hosts predate the public module. Public module state
	// must have a registry, including a disabled empty registry.
	if ctx.KVStore(k.storeKey).Get(moduleParamsKey) == nil {
		return nil
	}
	changed, e := registry.Reconcile(newSDKStore(ctx, k.storeKey, false), func(p registry.Point) (bool, error) {
		var h chainhash.Hash
		copy(h[:], p.Hash)
		v, e := c.Header(h)
		return e == nil && v.Canonical && uint32(v.Height) == p.Height, e
	})
	if e != nil {
		return e
	}
	for _, v := range changed {
		ctx.EventManager().EmitEvent(sdk.NewEvent("address_activation_disputed", sdk.NewAttribute("recipient", v.Entry.Recipient), sdk.NewAttribute("registration_id", strconv.FormatUint(v.Registration.ID, 10))))
	}
	return nil
}
