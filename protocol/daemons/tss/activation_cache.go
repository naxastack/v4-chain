package tss

import (
	"crypto/sha256"
	core "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

// An in-process completion cache, never authorization or a disk trust anchor.
// A restart revalidates local shares. Execution still verifies current private
// state before reserving a new maintenance session. Owned by the poll loop only.
type activationCache map[[32]byte][32]byte

func (c *activationCache) reconcile(home string, task types.TSSCeremony, activate func(string, types.TSSCeremony) error) error {
	if task.Status != "Active" {
		return nil
	}
	if len(task.TaskId) != 32 {
		return ErrLocalRecoveryRequired
	}
	raw, e := task.Marshal()
	if e != nil {
		return e
	}
	if len(raw) > 256<<10 {
		return core.ErrResource
	}
	var id [32]byte
	copy(id[:], task.TaskId)
	digest := sha256.Sum256(raw)
	old, found := (*c)[id]
	if found && old == digest {
		return nil
	}
	if !found && len(*c) >= 4096 {
		return core.ErrResource
	}
	if e = activate(home, task); e != nil {
		return e
	}
	if *c == nil {
		*c = make(activationCache)
	}
	(*c)[id] = digest
	return nil
}
