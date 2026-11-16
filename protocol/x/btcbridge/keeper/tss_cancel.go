package keeper

import (
	"errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func (k Keeper) CancelTSSCeremony(ctx sdk.Context, m types.MsgCancelTSSCeremony) (bool, error) {
	if k.tssAuthority == "" || m.Authority != k.tssAuthority {
		return false, errors.New("TSS governance authority required")
	}
	if len(m.TaskId) != 32 {
		return false, errors.New("invalid TSS cancellation task")
	}
	task, ok, e := k.TSSTask(ctx, m.TaskId)
	if e != nil {
		return false, e
	}
	if !ok {
		return false, errors.New("unknown TSS task")
	}
	if task.Status == "Cancelled" {
		return true, nil
	}
	if task.Status != "Authorized" {
		return false, errors.New("only unactivated TSS authorization can be cancelled")
	}
	task.Status = "Cancelled"
	raw, e := task.Marshal()
	if e != nil {
		return false, e
	}
	// Keep wallet lock/candidate/session: prepared nodes must not return to old signing.
	ctx.KVStore(k.storeKey).Set(taskKey(m.TaskId), raw)
	return false, nil
}
