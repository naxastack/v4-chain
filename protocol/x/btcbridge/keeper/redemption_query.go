package keeper

import (
	"bytes"
	"context"
	storetypes "cosmossdk.io/store/types"
	"encoding/hex"
	"encoding/json"
	"github.com/btcsuite/btcd/chaincfg"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func (q queryServer) WithdrawalParams(c context.Context, msg *types.QueryWithdrawalParamsRequest) (*types.QueryWithdrawalParamsResponse, error) {
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	ctx := sdk.UnwrapSDKContext(c)
	p, e := q.ModuleParams(ctx)
	if e != nil {
		return nil, e
	}
	t, e := redemption.GetTotals(sdkReader{ctx.KVStore(q.storeKey)})
	if e != nil {
		return nil, e
	}
	return &types.QueryWithdrawalParamsResponse{Params: p.EffectiveWithdrawalParams(), OpenRequests: t.Open, LockedSat: t.LockedSat}, nil
}
func (q queryServer) Withdrawal(c context.Context, msg *types.QueryWithdrawalRequest) (*types.QueryWithdrawalResponse, error) {
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	id, e := types.WithdrawalID(msg.RequestId)
	if e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(c)
	r, ok, e := redemption.GetRequest(sdkReader{ctx.KVStore(q.storeKey)}, id)
	if e != nil {
		return nil, e
	}
	if !ok {
		return nil, status.Error(codes.NotFound, "withdrawal not found")
	}
	return &types.QueryWithdrawalResponse{Request: withdrawalView(r)}, nil
}
func (q queryServer) Withdrawals(c context.Context, msg *types.QueryWithdrawalsRequest) (*types.QueryWithdrawalsResponse, error) {
	if msg == nil || msg.Limit > 100 || (len(msg.PageKey) != 0 && len(msg.PageKey) != 32) {
		return nil, redemption.ErrInvalid
	}
	if _, e := sdk.AccAddressFromBech32(msg.Owner); e != nil {
		return nil, e
	}
	limit := msg.Limit
	if limit == 0 {
		limit = 20
	}
	ctx := sdk.UnwrapSDKContext(c)
	w := sdkReader{ctx.KVStore(q.storeKey)}
	prefix := redemption.OwnerPrefix(msg.Owner)
	start := bytes.Clone(prefix)
	if len(msg.PageKey) > 0 {
		start = append(start, []byte(hex.EncodeToString(msg.PageKey))...)
	}
	it := ctx.KVStore(q.storeKey).Iterator(start, storetypes.PrefixEndBytes(prefix))
	defer it.Close()
	out := &types.QueryWithdrawalsResponse{}
	for ; it.Valid(); it.Next() {
		if e := it.Error(); e != nil {
			return nil, e
		}
		key := bytes.TrimPrefix(it.Key(), prefix)
		idb, e := hex.DecodeString(string(key))
		if e != nil || len(idb) != 32 {
			return nil, redemption.ErrState
		}
		if bytes.Equal(idb, msg.PageKey) {
			continue
		}
		if uint64(len(out.Requests)) == limit {
			out.NextKey = out.Requests[len(out.Requests)-1].RequestId
			break
		}
		id, _ := types.WithdrawalID(idb)
		r, ok, e := redemption.GetRequest(w, id)
		if e != nil {
			return nil, e
		}
		if !ok || r.Owner != msg.Owner {
			return nil, redemption.ErrState
		}
		out.Requests = append(out.Requests, withdrawalView(r))
	}
	return out, nil
}
func (q queryServer) WithdrawalPlan(c context.Context, msg *types.QueryWithdrawalPlanRequest) (*types.QueryWithdrawalPlanResponse, error) {
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	id, e := types.WithdrawalID(msg.RequestId)
	if e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(c)
	p, ok, e := redemption.GetPlan(sdkReader{ctx.KVStore(q.storeKey)}, id, msg.Revision)
	if e != nil {
		return nil, e
	}
	if !ok {
		return nil, status.Error(codes.NotFound, "withdrawal plan not found")
	}
	view := planView(p)
	view.ValidationStatus = p.State
	if p.State == redemption.Planned {
		view.ValidationStatus = "ReadyForRevalidation"
		checkCtx := ctx
		if ctx.IsCheckTx() {
			var seal registrySeal
			raw := ctx.KVStore(q.storeKey).Get(registrySealKey)
			if len(raw) == 0 || len(raw) > 512 || json.Unmarshal(raw, &seal) != nil || seal.Chain != ctx.ChainID() || seal.Height < 1 || len(seal.Hash) != 32 {
				view.ValidationStatus = "Blocked: historical registry seal unavailable"
				return &types.QueryWithdrawalPlanResponse{Plan: view}, nil
			}
			checkCtx = ctx.WithBlockHeight(seal.Height)
		}
		if _, e = q.ValidateForAuthorization(checkCtx, id, msg.Revision); e != nil {
			view.ValidationStatus = "Blocked: " + e.Error()
		}
	}
	return &types.QueryWithdrawalPlanResponse{Plan: view}, nil
}
func (q queryServer) WithdrawalInput(c context.Context, msg *types.QueryWithdrawalInputRequest) (*types.QueryWithdrawalInputResponse, error) {
	if msg == nil || len(msg.Txid) != 32 {
		return nil, redemption.ErrInvalid
	}
	ctx := sdk.UnwrapSDKContext(c)
	op := classification.Outpoint{Genesis: *chaincfg.RegressionNetParams.GenesisHash, Vout: msg.Vout}
	copy(op.TxID[:], msg.Txid)
	r, ok, e := redemption.GetReservation(sdkReader{ctx.KVStore(q.storeKey)}, op)
	if e != nil {
		return nil, e
	}
	out := &types.QueryWithdrawalInputResponse{Reserved: ok}
	if ok {
		out.RequestId = r.RequestID[:]
		out.PlanId = r.PlanID[:]
		out.Revision = r.Revision
	}
	return out, nil
}
