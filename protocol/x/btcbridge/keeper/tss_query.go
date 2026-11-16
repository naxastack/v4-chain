package keeper

import (
	"context"
	"encoding/binary"
	"errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func (q queryServer) TSSState(goCtx context.Context, req *types.QueryTSSStateRequest) (*types.QueryTSSStateResponse, error) {
	if req == nil || (len(req.WalletId) != 0 && len(req.WalletId) != 32) || (len(req.TaskId) != 0 && len(req.TaskId) != 32) {
		return nil, errors.New("invalid TSS query")
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	out := &types.QueryTSSStateResponse{Height: ctx.BlockHeight()}
	if len(req.WalletId) != 0 {
		c, ok, e := q.CurrentTSSCommittee(ctx, req.WalletId)
		if e != nil {
			return nil, e
		}
		if ok {
			out.Current = &c
		}
		pending, found, err := q.PendingTSSCommittee(ctx, req.WalletId)
		if err != nil {
			return nil, err
		}
		if found {
			out.Pending = &pending
		}
	}
	kv := ctx.KVStore(q.storeKey)
	if b := kv.Get(tssSequenceKey); b != nil {
		if len(b) != 8 {
			return nil, errors.New("invalid TSS sequence")
		}
		out.LastSequence = binary.BigEndian.Uint64(b)
	}
	if len(req.TaskId) != 0 {
		task, ok, e := q.TSSTask(ctx, req.TaskId)
		if e != nil {
			return nil, e
		}
		if ok {
			out.Tasks = append(out.Tasks, task)
		}
		return out, nil
	}
	if req.AfterSequence > out.LastSequence {
		return nil, errors.New("TSS cursor ahead of state")
	}
	end := out.LastSequence
	if end-req.AfterSequence > 32 {
		end = req.AfterSequence + 32
	}
	for seq := req.AfterSequence + 1; seq <= end; seq++ {
		b := make([]byte, 8)
		binary.BigEndian.PutUint64(b, seq)
		id := kv.Get(append([]byte("btc/tss/v1/order/"), b...))
		task, ok, e := q.TSSTask(ctx, id)
		if e != nil {
			return nil, e
		}
		if !ok {
			return nil, errors.New("missing sequenced TSS task")
		}
		out.Tasks = append(out.Tasks, task)
		out.NextSequence = seq
	}
	return out, nil
}
