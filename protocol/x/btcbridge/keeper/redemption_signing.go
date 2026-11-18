package keeper

import (
	"bytes"
	"context"
	"encoding/json"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func (k Keeper) CheckUnsignedRoot(ctx sdk.Context, root []byte) error {
	if len(root) != 32 {
		return redemption.ErrInvalid
	}
	var id [32]byte
	copy(id[:], root)
	n, e := redemption.RootUnsigned(sdkReader{ctx.KVStore(k.storeKey)}, id)
	if e != nil {
		return e
	}
	if n != 0 {
		return redemption.ErrConflict
	}
	return nil
}

// ValidateAuthorizedExecution verifies committed execution eligibility, not an
// initial grant. Never call the pre-permit ValidateForAuthorization here.
func (k Keeper) ValidateAuthorizedExecution(ctx sdk.Context, id [32]byte) (redemption.SigningContract, redemption.SignPermit, redemption.SignAttempt, error) {
	var a redemption.SignAttempt
	c, e := k.validateAuthorizedSources(ctx, id)
	if e != nil {
		return c, redemption.SignPermit{}, a, e
	}
	_, p, e := redemption.ValidateAuthorizedContract(sdkReader{ctx.KVStore(k.storeKey)}, id)
	if e != nil {
		return c, p, a, e
	}
	a, ok, e := redemption.LatestSignAttempt(sdkReader{ctx.KVStore(k.storeKey)}, id)
	if e != nil {
		return c, p, a, e
	}
	if !ok || uint64(ctx.BlockHeight()) < a.AuthorizedHeight || uint64(ctx.BlockHeight()) >= a.NotAfterHeight {
		return c, p, a, redemption.ErrConflict
	}
	return c, p, a, nil
}

func (m msgServer) AuthorizeWithdrawal(goctx context.Context, msg *types.MsgAuthorizeWithdrawal) (*types.MsgAuthorizeWithdrawalResponse, error) {
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	if e := msg.ValidateBasic(); e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(goctx)
	id, _ := types.WithdrawalID(msg.RequestId)
	pid, _ := types.WithdrawalID(msg.PlanId)
	if old, ok, e := redemption.LoadPermit(sdkReader{ctx.KVStore(m.storeKey)}, id); e != nil {
		return nil, e
	} else if ok {
		if old.PlanID != pid {
			return nil, redemption.ErrConflict
		}
		raw, _ := json.Marshal(old)
		return &types.MsgAuthorizeWithdrawalResponse{PermitJson: raw}, nil
	}
	r, ok, e := redemption.GetRequest(sdkReader{ctx.KVStore(m.storeKey)}, id)
	if e != nil {
		return nil, e
	}
	if !ok {
		return nil, redemption.ErrInvalid
	}
	plan, e := m.ValidateForAuthorization(ctx, id, r.Revision)
	if e != nil {
		return nil, e
	}
	if plan.ID != pid {
		return nil, redemption.ErrConflict
	}
	committee, ok, e := m.CurrentTSSCommittee(ctx, plan.Inputs[0].WalletID[:])
	if e != nil {
		return nil, e
	}
	if !ok || committee.RequiredSigners < 2 || committee.RequiredSigners > 4 {
		return nil, redemption.ErrInvalid
	}
	cache, write := ctx.CacheContext()
	changes, eventErr := m.newBTCEventChanges(cache, false)
	if eventErr != nil {
		return nil, eventErr
	}
	if eventErr = m.watchBTCWithdrawal(cache, changes, id); eventErr != nil {
		return nil, eventErr
	}

	p, e := redemption.Authorize(sdkWriter{sdkReader{cache.KVStore(m.storeKey)}}, id, pid, uint16(committee.RequiredSigners), uint64(ctx.BlockHeight()))
	if e != nil {
		return nil, e
	}
	raw, e := json.Marshal(p)
	if e != nil {
		return nil, e
	}
	if eventErr = m.flushBTCEvents(cache, changes); eventErr != nil {
		return nil, eventErr
	}
	write()
	ctx.EventManager().EmitEvent(sdk.NewEvent("btc_withdrawal_authorized", sdk.NewAttribute("permit_id", fmtID(p.ID))))
	return &types.MsgAuthorizeWithdrawalResponse{PermitJson: raw}, nil
}
func (m msgServer) StartWithdrawalSignAttempt(goctx context.Context, msg *types.MsgStartWithdrawalSignAttempt) (*types.MsgStartWithdrawalSignAttemptResponse, error) {
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	if e := msg.ValidateBasic(); e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(goctx)
	id, _ := types.WithdrawalID(msg.PermitId)
	p, ok, e := redemption.GetPermitByID(sdkReader{ctx.KVStore(m.storeKey)}, id)
	if e != nil {
		return nil, e
	}
	if !ok {
		return nil, redemption.ErrInvalid
	}
	// Expiry of the prior attempt permits a fresh one; contract/source validation
	// must not incorrectly require that the old attempt is still executable.
	c, e := m.validateAuthorizedSources(ctx, p.RequestID)
	if e != nil {
		return nil, e
	}
	committee, ok, e := m.CurrentTSSCommittee(ctx, c.Plan.Inputs[0].WalletID[:])
	if e != nil {
		return nil, e
	}
	if !ok {
		return nil, redemption.ErrInvalid
	}
	signers := make([]uint16, len(msg.Signers))
	for i, s := range msg.Signers {
		signers[i] = uint16(s)
	}
	member := func(slot uint16) bool {
		for _, v := range committee.Members {
			if v.Slot == uint32(slot) {
				return true
			}
		}
		return false
	}
	cache, write := ctx.CacheContext()
	changes, eventErr := m.newBTCEventChanges(cache, false)
	if eventErr != nil {
		return nil, eventErr
	}
	if eventErr = m.watchBTCWithdrawal(cache, changes, p.RequestID); eventErr != nil {
		return nil, eventErr
	}

	a, e := redemption.StartSignAttempt(sdkWriter{sdkReader{cache.KVStore(m.storeKey)}}, p.RequestID, signers, uint64(ctx.BlockHeight()), member)
	if e != nil {
		return nil, e
	}
	raw, e := json.Marshal(a)
	if e != nil {
		return nil, e
	}
	if eventErr = m.flushBTCEvents(cache, changes); eventErr != nil {
		return nil, eventErr
	}
	write()
	return &types.MsgStartWithdrawalSignAttemptResponse{AttemptJson: raw}, nil
}
func (k Keeper) validateAuthorizedSources(ctx sdk.Context, id [32]byte) (redemption.SigningContract, error) {
	c, _, e := redemption.ValidateAuthorizedContract(sdkReader{ctx.KVStore(k.storeKey)}, id)
	if e != nil {
		return c, e
	}
	if c.Request.State != redemption.AuthorizedState {
		return c, redemption.ErrConflict
	}
	if e = k.CheckRedemptionFence(ctx); e != nil {
		return c, e
	}
	if e = k.checkWithdrawalDestination(ctx, c.Request.Script); e != nil {
		return c, e
	}
	for _, u := range c.Plan.Inputs {
		v, e := k.ResolveSpendableUTXO(ctx, u.Outpoint)
		if e != nil {
			return c, e
		}
		a, _ := json.Marshal(v)
		b, _ := json.Marshal(u)
		if !bytes.Equal(a, b) {
			return c, redemption.ErrConflict
		}
		res, ok, e := redemption.GetReservation(sdkReader{ctx.KVStore(k.storeKey)}, u.Outpoint)
		if e != nil {
			return c, e
		}
		if !ok || res != (redemption.Reservation{RequestID: id, PlanID: c.Plan.ID, Revision: c.Plan.Revision}) {
			return c, redemption.ErrState
		}
	}
	return c, k.checkEscrow(ctx)
}
func (m msgServer) SubmitWithdrawalSignature(goctx context.Context, msg *types.MsgSubmitWithdrawalSignature) (*types.MsgSubmitWithdrawalSignatureResponse, error) {
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	if e := msg.ValidateBasic(); e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(goctx)
	id, _ := types.WithdrawalID(msg.PermitId)
	p, ok, e := redemption.GetPermitByID(sdkReader{ctx.KVStore(m.storeKey)}, id)
	if e != nil {
		return nil, e
	}
	if !ok {
		return nil, redemption.ErrInvalid
	}
	ctx.GasMeter().ConsumeGas(3000000, "bounded withdrawal full script verification")
	cache, write := ctx.CacheContext()
	changes, eventErr := m.newBTCEventChanges(cache, false)
	if eventErr != nil {
		return nil, eventErr
	}
	if eventErr = m.watchBTCWithdrawal(cache, changes, p.RequestID); eventErr != nil {
		return nil, eventErr
	}

	s, e := redemption.SubmitSigned(sdkWriter{sdkReader{cache.KVStore(m.storeKey)}}, p.RequestID, msg.SignedTx, uint64(ctx.BlockHeight()))
	if e != nil {
		return nil, e
	}
	raw, e := json.Marshal(s)
	if e != nil {
		return nil, e
	}
	if eventErr = m.flushBTCEvents(cache, changes); eventErr != nil {
		return nil, eventErr
	}
	write()
	ctx.EventManager().EmitEvent(sdk.NewEvent("btc_withdrawal_signed", sdk.NewAttribute("permit_id", fmtID(p.ID))))
	return &types.MsgSubmitWithdrawalSignatureResponse{SignedJson: raw}, nil
}
func (q queryServer) WithdrawalPermit(goctx context.Context, msg *types.QueryWithdrawalPermitRequest) (*types.QueryWithdrawalPermitResponse, error) {
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	id, e := types.WithdrawalID(msg.RequestId)
	if e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(goctx)
	p, ok, e := redemption.LoadPermit(sdkReader{ctx.KVStore(q.storeKey)}, id)
	if e != nil {
		return nil, e
	}
	if !ok {
		return nil, redemption.ErrInvalid
	}
	raw, e := json.Marshal(p)
	return &types.QueryWithdrawalPermitResponse{PermitJson: raw}, e
}
func (q queryServer) WithdrawalSignAttempt(goctx context.Context, msg *types.QueryWithdrawalSignAttemptRequest) (*types.QueryWithdrawalSignAttemptResponse, error) {
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	id, e := types.WithdrawalID(msg.PermitId)
	if e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(goctx)
	w := sdkReader{ctx.KVStore(q.storeKey)}
	p, ok, e := redemption.GetPermitByID(w, id)
	if e != nil {
		return nil, e
	}
	if !ok {
		return nil, redemption.ErrInvalid
	}
	a, ok, e := redemption.LatestSignAttempt(w, p.RequestID)
	if e != nil {
		return nil, e
	}
	if !ok {
		return nil, redemption.ErrInvalid
	}
	raw, e := json.Marshal(a)
	return &types.QueryWithdrawalSignAttemptResponse{AttemptJson: raw}, e
}
func (q queryServer) WithdrawalSigned(goctx context.Context, msg *types.QueryWithdrawalSignedRequest) (*types.QueryWithdrawalSignedResponse, error) {
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	id, e := types.WithdrawalID(msg.PermitId)
	if e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(goctx)
	w := sdkReader{ctx.KVStore(q.storeKey)}
	p, ok, e := redemption.GetPermitByID(w, id)
	if e != nil {
		return nil, e
	}
	if !ok {
		return nil, redemption.ErrInvalid
	}
	s, ok, e := redemption.LoadSigned(w, p.RequestID)
	if e != nil {
		return nil, e
	}
	if !ok {
		return nil, redemption.ErrInvalid
	}
	raw, e := json.Marshal(s)
	return &types.QueryWithdrawalSignedResponse{SignedJson: raw}, e
}
func (q queryServer) WithdrawalSettlement(goctx context.Context, msg *types.QueryWithdrawalSettlementRequest) (*types.QueryWithdrawalSettlementResponse, error) {
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	id, e := types.WithdrawalID(msg.PermitId)
	if e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(goctx)
	phase, e := q.WithdrawalSettlementPhase(ctx, id)
	if e != nil {
		return nil, e
	}
	return &types.QueryWithdrawalSettlementResponse{Phase: phase, Displaced: phase == redemption.PhaseRestricted}, nil
}
