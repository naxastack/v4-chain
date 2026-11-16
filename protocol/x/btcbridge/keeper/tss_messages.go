package keeper

import (
	"context"
	"errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"strconv"
)

func (s msgServer) AuthorizeTSSRecovery(goCtx context.Context, m *types.MsgAuthorizeTSSRecovery) (*types.MsgAuthorizeTSSRecoveryResponse, error) {
	if m == nil {
		return nil, errors.New("missing TSS recovery authorization")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	if e := s.Keeper.AuthorizeTSSRecovery(ctx, *m); e != nil {
		return nil, e
	}
	ctx.EventManager().EmitEvent(sdk.NewEvent("tss_recovery_authorized"))
	return &types.MsgAuthorizeTSSRecoveryResponse{}, nil
}

func (s msgServer) CancelTSSCeremony(goCtx context.Context, m *types.MsgCancelTSSCeremony) (*types.MsgCancelTSSCeremonyResponse, error) {
	if m == nil {
		return nil, errors.New("missing TSS cancellation")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	duplicate, e := s.Keeper.CancelTSSCeremony(ctx, *m)
	if e != nil {
		return nil, e
	}
	if !duplicate {
		ctx.EventManager().EmitEvent(sdk.NewEvent("tss_ceremony_cancelled"))
	}
	return &types.MsgCancelTSSCeremonyResponse{AlreadyCancelled: duplicate}, nil
}

func (s msgServer) SubmitTSSActivation(goCtx context.Context, m *types.MsgSubmitTSSActivation) (*types.MsgSubmitTSSActivationResponse, error) {
	if m == nil {
		return nil, errors.New("missing TSS activation")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	duplicate, e := s.Keeper.SubmitTSSActivation(ctx, *m)
	if e != nil {
		return nil, e
	}
	if !duplicate {
		ctx.EventManager().EmitEvent(sdk.NewEvent("tss_ceremony_activated"))
	}
	return &types.MsgSubmitTSSActivationResponse{AlreadyActive: duplicate}, nil
}

func (s msgServer) AuthorizeTSSCeremony(goCtx context.Context, m *types.MsgAuthorizeTSSCeremony) (*types.MsgAuthorizeTSSCeremonyResponse, error) {
	if m == nil {
		return nil, errors.New("missing TSS authorization")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	if e := s.Keeper.AuthorizeTSSCeremony(ctx, *m); e != nil {
		return nil, e
	}
	ctx.EventManager().EmitEvent(sdk.NewEvent("tss_ceremony_authorized"))
	return &types.MsgAuthorizeTSSCeremonyResponse{}, nil
}

func (s msgServer) ProposeTSSConfig(goCtx context.Context, m *types.MsgProposeTSSConfig) (*types.MsgProposeTSSConfigResponse, error) {
	if m == nil {
		return nil, errors.New("missing TSS configuration request")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	if e := s.Keeper.ProposeTSSConfig(ctx, *m); e != nil {
		return nil, e
	}
	ctx.EventManager().EmitEvent(sdk.NewEvent("tss_configuration_proposed", sdk.NewAttribute("version", strconv.FormatUint(m.Committee.Version, 10))))
	return &types.MsgProposeTSSConfigResponse{}, nil
}
