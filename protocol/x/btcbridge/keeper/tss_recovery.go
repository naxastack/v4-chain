package keeper

import (
	"errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

// AuthorizeTSSRecovery reauthorizes the exact original prepared result. It does
// not replace task identities, members, manifests, epochs or SDK session IDs.
func (k Keeper) AuthorizeTSSRecovery(ctx sdk.Context, m types.MsgAuthorizeTSSRecovery) error {
	if k.tssAuthority == "" || m.Authority != k.tssAuthority {
		return errors.New("TSS governance authority required")
	}
	if len(m.TaskId) != 32 || len(m.OriginalCertificate) == 0 || len(m.OriginalCertificate) > 65536 || ctx.BlockHeight() < 1 || m.ValidFromHeight < uint64(ctx.BlockHeight()) || m.ValidUntilHeight < m.ValidFromHeight || m.ValidFromHeight > uint64(^uint64(0)>>1) {
		return errors.New("invalid TSS recovery request")
	}
	task, ok, e := k.TSSTask(ctx, m.TaskId)
	if e != nil {
		return e
	}
	if !ok {
		return errors.New("unknown TSS recovery task")
	}
	if task.RecoveryPriorStatus != "" {
		return errors.New("TSS recovery already authorized")
	}
	if task.Status != "Cancelled" && (task.Status != "Authorized" || uint64(ctx.BlockHeight()) <= task.ValidUntilHeight) {
		return errors.New("TSS task is not cancelled or expired")
	}
	// Validate against the unchanged old committee/result in a disposable cache.
	shadow, _ := ctx.CacheContext()
	trial := task
	trial.Status = "Authorized"
	trial.ValidFromHeight = m.ValidFromHeight
	trial.ValidUntilHeight = m.ValidUntilHeight
	raw, e := trial.Marshal()
	if e != nil {
		return e
	}
	shadow.KVStore(k.storeKey).Set(taskKey(task.TaskId), raw)
	if _, e = k.SubmitTSSActivation(shadow.WithBlockHeight(int64(m.ValidFromHeight)), types.MsgSubmitTSSActivation{Sender: m.Authority, TaskId: m.TaskId, Certificate: m.OriginalCertificate}); e != nil {
		return e
	}
	task.RecoveryPriorStatus = task.Status
	task.Status = "RecoveryAuthorized"
	task.RecoveryFromHeight = m.ValidFromHeight
	task.RecoveryUntilHeight = m.ValidUntilHeight
	task.RecoveryCertificate = append([]byte(nil), m.OriginalCertificate...)
	raw, e = task.Marshal()
	if e != nil {
		return e
	}
	ctx.KVStore(k.storeKey).Set(taskKey(task.TaskId), raw)
	return nil
}
