package keeper

import (
	"context"
	"encoding/json"
	"errors"

	errorsmod "cosmossdk.io/errors"
	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/headers"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var moduleParamsKey = []byte{0x02}

func (k Keeper) ModuleParams(ctx sdk.Context) (types.Params, error) {
	b := ctx.KVStore(k.storeKey).Get(moduleParamsKey)
	if b == nil {
		return types.Params{}, ErrUninitialized
	}
	var p types.Params
	if e := json.Unmarshal(b, &p); e != nil {
		return p, e
	}
	if e := p.Validate(); e != nil {
		return p, e
	}
	host, e := k.params(ctx)
	if e != nil {
		return p, e
	}
	if host.RuleVersion != p.RuleVersion || host.Headers != p.HeaderConfig() {
		return p, errors.New("inconsistent Bitcoin host/module configuration")
	}
	return p, nil
}
func (k Keeper) InitModuleGenesis(ctx sdk.Context, g types.GenesisState) error {
	if e := g.Validate(); e != nil {
		return e
	}
	cache, write := ctx.CacheContext()
	if e := k.InitGenesis(cache, Genesis{Params: Params{RuleVersion: g.Params.RuleVersion, Headers: g.Params.HeaderConfig()}, Snapshot: g.HeaderSnapshot}); e != nil {
		return e
	}
	b, e := json.Marshal(g.Params)
	if e != nil {
		return e
	}
	cache.KVStore(k.storeKey).Set(moduleParamsKey, b)
	if e := k.initRegistry(cache, g.Registry); e != nil {
		return e
	}
	if e := k.initEvidence(cache, g.Evidence, g.Params); e != nil {
		return e
	}
	if e := k.initIssuance(cache, g); e != nil {
		return e
	}
	if e := k.initTSSGenesis(cache, g.Tss); e != nil {
		return e
	}
	if e := k.initDerivedAddressGenesis(cache, g.Registry); e != nil {
		return e
	}
	if e := k.initRedemption(cache, g.WithdrawalSnapshot); e != nil {
		return e
	}
	// Supply/change provenance now depends on imported permanent settlements.
	if e := k.validateIssuanceSnapshot(cache, g.Params); e != nil {
		return e
	}
	write()
	return nil
}
func (k Keeper) ExportModuleGenesis(ctx sdk.Context) (*types.GenesisState, error) {
	p, e := k.ModuleParams(ctx)
	if e != nil {
		return nil, e
	}
	g, e := k.ExportGenesis(ctx)
	if e != nil {
		return nil, e
	}
	r, e := k.exportRegistry(ctx)
	if e != nil {
		return nil, e
	}
	ev, e := k.exportEvidence(ctx, p)
	if e != nil {
		return nil, e
	}
	issue, e := k.exportIssuance(ctx)
	if e != nil {
		return nil, e
	}
	tssGenesis, e := k.exportTSSGenesis(ctx)
	if e != nil {
		return nil, e
	}
	withdrawal, e := k.exportRedemption(ctx)
	if e != nil {
		return nil, e
	}
	return &types.GenesisState{WithdrawalSnapshot: withdrawal, Params: p, HeaderSnapshot: g.Snapshot, Registry: r, Evidence: ev, IssuanceSnapshot: issue, Tss: tssGenesis}, nil
}
func protoTip(t headers.Tip) types.HeaderTip {
	return types.HeaderTip{Hash: append([]byte(nil), t.Hash[:]...), Height: uint32(t.Height), Revision: t.Revision, LastProgress: t.LastProgress}
}

type msgServer struct{ Keeper }

func NewMsgServerImpl(k Keeper) types.MsgServer { return msgServer{k} }
func (m msgServer) SubmitHeaders(goCtx context.Context, msg *types.MsgSubmitHeaders) (*types.MsgSubmitHeadersResponse, error) {
	if msg == nil {
		return nil, types.ErrInvalidHeaders
	}
	if e := msg.ValidateBasic(); e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	p, e := m.ModuleParams(ctx)
	if e != nil {
		return nil, errorsmod.Wrap(types.ErrStateUnavailable, e.Error())
	}
	if !p.Enabled {
		return nil, types.ErrDisabled
	}
	if p.Network != msg.Network || p.RuleVersion != msg.RuleVersion {
		return nil, types.ErrNetwork
	}
	if len(msg.Headers) > int(p.MaxBatch) {
		return nil, errorsmod.Wrap(types.ErrInvalidHeaders, "configured batch limit exceeded")
	}
	r, e := m.Keeper.SubmitHeaders(ctx, msg.Headers)
	if e != nil {
		var rule blockchain.RuleError
		switch {
		case errors.Is(e, headers.ErrUnknownParent):
			return nil, types.ErrMissingParent
		case errors.As(e, &rule) && rule.ErrorCode == blockchain.ErrTimeTooNew:
			return nil, types.ErrFutureHeader
		case errors.Is(e, headers.ErrContextBudget):
			return nil, types.ErrBudget
		case errors.Is(e, headers.ErrRecoveryRequired):
			return nil, types.ErrRecovery
		case errors.As(e, &rule):
			return nil, errorsmod.Wrap(types.ErrInvalidHeaders, e.Error())
		default:
			return nil, errorsmod.Wrap(types.ErrStateUnavailable, e.Error())
		}
	}
	out := &types.MsgSubmitHeadersResponse{Tip: protoTip(r.Tip), Selected: len(r.Transition.Added) > 0, RecoveryRequired: r.RecoveryRequired}
	if len(r.Transition.Added) > 0 {
		out.CommonAncestor = append([]byte(nil), r.Transition.CommonAncestor[:]...)
	}
	for _, h := range r.Transition.Removed {
		out.Removed = append(out.Removed, append([]byte(nil), h[:]...))
	}
	for _, h := range r.Transition.Added {
		out.Added = append(out.Added, append([]byte(nil), h[:]...))
	}
	return out, nil
}

type queryServer struct{ Keeper }

func NewQueryServer(k Keeper) types.QueryServer { return queryServer{k} }
func (q queryServer) Status(goCtx context.Context, req *types.QueryStatusRequest) (*types.QueryStatusResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "nil status request")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	p, e := q.ModuleParams(ctx)
	if e != nil {
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	s, e := q.Keeper.Status(ctx)
	if e != nil {
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	return &types.QueryStatusResponse{Params: p, Tip: protoTip(s.Tip), Ready: p.Enabled && s.Ready, RecoveryRequired: !s.Ready, IssuanceReady: false}, nil
}
func (q queryServer) Header(goCtx context.Context, req *types.QueryHeaderRequest) (*types.QueryHeaderResponse, error) {
	if req == nil || len(req.Hash) != 32 {
		return nil, status.Error(codes.InvalidArgument, "hash must contain 32 raw Bitcoin bytes")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	p, e := q.ModuleParams(ctx)
	if e != nil {
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	var hash chainhash.Hash
	copy(hash[:], req.Hash)
	h, e := q.Keeper.Header(ctx, hash)
	if e != nil {
		if errors.Is(e, headers.ErrUnknownParent) {
			return nil, status.Error(codes.NotFound, "unknown Bitcoin header")
		}
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	s, e := q.Keeper.Status(ctx)
	if e != nil {
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	var confirmations int32
	if p.Enabled && s.Ready && h.Canonical {
		confirmations, e = q.Keeper.Confirmations(ctx, hash)
		if e != nil {
			return nil, status.Error(codes.FailedPrecondition, e.Error())
		}
	}
	return &types.QueryHeaderResponse{Header: h.Raw, Height: uint32(h.Height), CumulativeWork: h.Work, Canonical: h.Canonical, Confirmations: uint32(confirmations), Ready: p.Enabled && s.Ready, Revision: s.Tip.Revision}, nil
}
