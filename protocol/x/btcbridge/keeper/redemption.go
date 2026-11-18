package keeper

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

type RedemptionBank interface {
	LockWithdrawal(sdk.Context, string, uint64) error
	RefundWithdrawal(sdk.Context, string, uint64) error
	BurnLockedWithdrawal(sdk.Context, uint64) error
	WithdrawalEscrowSat(sdk.Context) (uint64, error)
}

func (k Keeper) WithRedemption(b RedemptionBank) Keeper { k.redemptionBank = b; return k }
func fmtID(id [32]byte) string                          { return hex.EncodeToString(id[:]) }
func withdrawalView(r redemption.Request) types.WithdrawalView {
	b, _ := json.Marshal(r)
	return types.WithdrawalView{RequestId: r.ID[:], Owner: r.Owner, State: r.State, GrossSat: r.GrossSat, MinReceiveSat: r.MinReceiveSat, MaxFeeSat: r.MaxFeeSat, Revision: r.Revision, DestinationScript: r.Script, ContractJson: b}
}
func planView(p redemption.Plan) types.WithdrawalPlanView {
	b, _ := json.Marshal(p)
	return types.WithdrawalPlanView{PlanId: p.ID[:], RequestId: p.RequestID[:], Revision: p.Revision, State: p.State, ExpiryHeight: p.Expiry, ReceiveSat: p.ReceiveSat, FeeSat: p.FeeSat, ChangeSat: p.ChangeSat, Vsize: p.VSize, UnsignedTx: p.UnsignedTx, ContractJson: b}
}
func (k Keeper) checkEscrow(ctx sdk.Context) error {
	if k.redemptionBank == nil {
		return redemption.ErrDisabled
	}
	t, e := redemption.GetTotals(sdkReader{ctx.KVStore(k.storeKey)})
	if e != nil {
		return e
	}
	n, e := k.redemptionBank.WithdrawalEscrowSat(ctx)
	if e != nil {
		return e
	}
	if n < t.LockedSat {
		return redemption.ErrState
	}
	return nil
}
func (m msgServer) ConfigureWithdrawalParams(c context.Context, msg *types.MsgConfigureWithdrawalParams) (*types.MsgConfigureWithdrawalParamsResponse, error) {
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	if e := msg.ValidateBasic(); e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(c)
	if m.tssAuthority == "" || msg.Authority != m.tssAuthority {
		return nil, types.ErrRegistryUnauthorized
	}
	p, e := m.ModuleParams(ctx)
	if e != nil {
		return nil, e
	}
	old := p.EffectiveWithdrawalParams()
	if old.Version == ^uint64(0) || msg.Params.Version != old.Version+1 {
		return nil, redemption.ErrConflict
	}
	p.Withdrawal = &msg.Params
	if e = p.Validate(); e != nil {
		return nil, e
	}
	b, e := json.Marshal(p)
	if e != nil {
		return nil, e
	}
	ctx.KVStore(m.storeKey).Set(moduleParamsKey, b)
	ctx.EventManager().EmitEvent(sdk.NewEvent("btc_withdrawal_policy_updated", sdk.NewAttribute("version", fmt.Sprint(msg.Params.Version))))
	return &types.MsgConfigureWithdrawalParamsResponse{}, nil
}
func (m msgServer) RequestWithdrawal(c context.Context, msg *types.MsgRequestWithdrawal) (*types.MsgRequestWithdrawalResponse, error) {
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	if e := msg.ValidateBasic(); e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(c)
	script, e := types.WithdrawalScript(msg.Destination)
	if e != nil {
		return nil, e
	}
	p, e := m.ModuleParams(ctx)
	if e != nil {
		return nil, e
	}
	wp := p.EffectiveWithdrawalParams()
	if ctx.BlockHeight() < 1 {
		return nil, redemption.ErrInvalid
	}
	r := redemption.Request{ChainID: ctx.ChainID(), Genesis: *chaincfg.RegressionNetParams.GenesisHash, Owner: msg.Owner, Script: script, GrossSat: msg.GrossSat, MinReceiveSat: msg.MinReceiveSat, MaxFeeSat: msg.MaxFeeSat, Policy: wp.Core(), PolicyVersion: wp.Version, CreatedHeight: uint64(ctx.BlockHeight()), State: redemption.Locked}
	copy(r.ClientID[:], msg.ClientId)
	r.ID = redemption.RequestID(r)
	old, found, e := redemption.GetRequest(sdkReader{ctx.KVStore(m.storeKey)}, r.ID)
	if e != nil {
		return nil, e
	}
	if found {
		r.Policy = old.Policy
		r.PolicyVersion = old.PolicyVersion
		r.CreatedHeight = old.CreatedHeight
	} else {
		if e = m.CheckRedemptionFence(ctx); e != nil {
			return nil, e
		}
		if e = m.checkWithdrawalDestination(ctx, script); e != nil {
			return nil, e
		}
	}
	cache, commit := ctx.CacheContext()
	changes, eventErr := m.newBTCEventChanges(cache, false)
	if eventErr != nil {
		return nil, eventErr
	}
	if eventErr = m.watchBTCWithdrawal(cache, changes, r.ID); eventErr != nil {
		return nil, eventErr
	}

	result, duplicate, e := redemption.CreateLocked(sdkWriter{sdkReader{cache.KVStore(m.storeKey)}}, r, func() error { return m.redemptionBank.LockWithdrawal(cache, r.Owner, r.GrossSat) })
	if e != nil {
		return nil, e
	}
	if e = m.checkEscrow(cache); e != nil {
		return nil, e
	}
	if eventErr = m.flushBTCEvents(cache, changes); eventErr != nil {
		return nil, eventErr
	}
	commit()
	ctx.EventManager().EmitEvent(sdk.NewEvent("btc_withdrawal_requested", sdk.NewAttribute("request_id", fmtID(result.ID))))
	return &types.MsgRequestWithdrawalResponse{Request: withdrawalView(result), AlreadyRequested: duplicate}, nil
}
func (m msgServer) ProposeWithdrawalPlan(c context.Context, msg *types.MsgProposeWithdrawalPlan) (*types.MsgProposeWithdrawalPlanResponse, error) {
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	if e := msg.ValidateBasic(); e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(c)
	if e := m.CheckRedemptionFence(ctx); e != nil {
		return nil, e
	}
	id, _ := types.WithdrawalID(msg.RequestId)
	r, ok, e := redemption.GetRequest(sdkReader{ctx.KVStore(m.storeKey)}, id)
	if e != nil {
		return nil, e
	}
	if !ok {
		return nil, redemption.ErrInvalid
	}
	if e = m.checkWithdrawalDestination(ctx, r.Script); e != nil {
		return nil, e
	}
	ctx.GasMeter().ConsumeGas(uint64(len(msg.Inputs))*150000, "bounded withdrawal input verification")
	inputs := make([]redemption.UTXO, 0, len(msg.Inputs))
	for _, v := range msg.Inputs {
		op := classification.Outpoint{Genesis: r.Genesis, Vout: v.Vout}
		copy(op.TxID[:], v.Txid)
		u, e := m.ResolveSpendableUTXO(ctx, op)
		if e != nil {
			return nil, e
		}
		inputs = append(inputs, u)
	}
	buildReq := r
	height := uint64(ctx.BlockHeight())
	if r.State == redemption.Planned {
		old, ok, e := redemption.GetPlan(sdkReader{ctx.KVStore(m.storeKey)}, id, r.Revision)
		if e != nil {
			return nil, e
		}
		if !ok || height >= old.Expiry {
			return nil, redemption.ErrConflict
		}
		buildReq.State = redemption.Locked
		buildReq.Revision = old.Revision - 1
		height = old.Height
	}
	plan, e := redemption.BuildUnsignedPlan(buildReq, inputs, msg.FeeRateSatVb, height)
	if e != nil {
		return nil, e
	}
	cache, commit := ctx.CacheContext()
	changes, eventErr := m.newBTCEventChanges(cache, false)
	if eventErr != nil {
		return nil, eventErr
	}
	if eventErr = m.watchBTCWithdrawal(cache, changes, id); eventErr != nil {
		return nil, eventErr
	}

	if e = redemption.ReservePlan(sdkWriter{sdkReader{cache.KVStore(m.storeKey)}}, id, plan); e != nil {
		return nil, e
	}
	if e = m.checkEscrow(cache); e != nil {
		return nil, e
	}
	if eventErr = m.flushBTCEvents(cache, changes); eventErr != nil {
		return nil, eventErr
	}
	commit()
	ctx.EventManager().EmitEvent(sdk.NewEvent("btc_withdrawal_planned", sdk.NewAttribute("plan_id", fmtID(plan.ID))))
	return &types.MsgProposeWithdrawalPlanResponse{Plan: planView(plan)}, nil
}
func (m msgServer) RevokeWithdrawalPlan(c context.Context, msg *types.MsgRevokeWithdrawalPlan) (*types.MsgRevokeWithdrawalPlanResponse, error) {
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	if e := msg.ValidateBasic(); e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(c)
	id, _ := types.WithdrawalID(msg.RequestId)
	cache, write := ctx.CacheContext()
	changes, eventErr := m.newBTCEventChanges(cache, false)
	if eventErr != nil {
		return nil, eventErr
	}
	if eventErr = m.watchBTCWithdrawal(cache, changes, id); eventErr != nil {
		return nil, eventErr
	}

	if e := redemption.Revoke(sdkWriter{sdkReader{cache.KVStore(m.storeKey)}}, id, msg.Owner); e != nil {
		return nil, e
	}
	if eventErr = m.flushBTCEvents(cache, changes); eventErr != nil {
		return nil, eventErr
	}
	write()
	ctx.EventManager().EmitEvent(sdk.NewEvent("btc_withdrawal_plan_revoked", sdk.NewAttribute("request_id", fmtID(id))))
	return &types.MsgRevokeWithdrawalPlanResponse{}, nil
}
func (m msgServer) CancelWithdrawal(c context.Context, msg *types.MsgCancelWithdrawal) (*types.MsgCancelWithdrawalResponse, error) {
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	if e := msg.ValidateBasic(); e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(c)
	id, _ := types.WithdrawalID(msg.RequestId)
	r, ok, e := redemption.GetRequest(sdkReader{ctx.KVStore(m.storeKey)}, id)
	if e != nil {
		return nil, e
	}
	if !ok || m.redemptionBank == nil {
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

	if e = redemption.Cancel(sdkWriter{sdkReader{cache.KVStore(m.storeKey)}}, id, msg.Owner, func() error { return m.redemptionBank.RefundWithdrawal(cache, msg.Owner, r.GrossSat) }); e != nil {
		return nil, e
	}
	if e = m.checkEscrow(cache); e != nil {
		return nil, e
	}
	if eventErr = m.flushBTCEvents(cache, changes); eventErr != nil {
		return nil, eventErr
	}
	write()
	if r.State != redemption.Canceled {
		ctx.EventManager().EmitEvent(sdk.NewEvent("btc_withdrawal_canceled", sdk.NewAttribute("request_id", fmtID(id))))
	}
	return &types.MsgCancelWithdrawalResponse{}, nil
}

// ValidateForAuthorization returns a checked public contract, never a permit.
func (k Keeper) ValidateForAuthorization(ctx sdk.Context, id [32]byte, revision uint64) (redemption.Plan, error) {
	var plan redemption.Plan
	if e := k.CheckRedemptionFence(ctx); e != nil {
		return plan, e
	}
	w := sdkReader{ctx.KVStore(k.storeKey)}
	if yes, e := redemption.Authorized(w, id); e != nil {
		return plan, e
	} else if yes {
		return plan, redemption.ErrConflict
	}
	r, ok, e := redemption.GetRequest(w, id)
	if e != nil {
		return plan, e
	}
	if !ok || r.State != redemption.Planned || r.Revision != revision {
		return plan, redemption.ErrInvalid
	}
	plan, ok, e = redemption.GetPlan(w, id, revision)
	if e != nil {
		return plan, e
	}
	if !ok || uint64(ctx.BlockHeight()) >= plan.Expiry || redemption.ValidateUnsignedPlan(r, plan) != nil {
		return plan, redemption.ErrInvalid
	}
	if e = k.checkWithdrawalDestination(ctx, r.Script); e != nil {
		return plan, e
	}
	for _, u := range plan.Inputs {
		v, e := k.ResolveSpendableUTXO(ctx, u.Outpoint)
		if e != nil {
			return plan, e
		}
		a, _ := json.Marshal(v)
		b, _ := json.Marshal(u)
		if !bytes.Equal(a, b) {
			return plan, redemption.ErrConflict
		}
		reservation, ok, e := redemption.GetReservation(w, u.Outpoint)
		if e != nil {
			return plan, e
		}
		if !ok || reservation != (redemption.Reservation{RequestID: id, PlanID: plan.ID, Revision: revision}) {
			return plan, redemption.ErrState
		}
	}
	return plan, k.checkEscrow(ctx)
}
