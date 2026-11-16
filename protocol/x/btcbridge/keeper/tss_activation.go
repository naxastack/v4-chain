package keeper

import (
	"bytes"
	"encoding/json"
	"errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func publicContextKey(wallet []byte) []byte { return append([]byte("btc/tss/v1/public/"), wallet...) }

// SubmitTSSActivation only verifies public certificates, never local readiness.
// Task completion, current committee and public context change atomically.
func (k Keeper) SubmitTSSActivation(ctx sdk.Context, m types.MsgSubmitTSSActivation) (bool, error) {
	if e := m.ValidateBasic(); e != nil {
		return false, e
	}
	task, found, e := k.TSSTask(ctx, m.TaskId)
	if e != nil {
		return false, e
	}
	if !found {
		return false, errors.New("unknown TSS task")
	}
	if task.Next == nil {
		return false, errors.New("missing persisted TSS candidate")
	}
	ctx.GasMeter().ConsumeGas(100000, "bounded TSS certificate verification")
	if task.Status == "Active" {
		if bytes.Equal(task.ActivationCertificate, m.Certificate) {
			return true, nil
		}
		return false, errors.New("conflicting TSS activation")
	}
	if task.Operation != "DKG" {
		if e = k.CheckUnsignedRoot(ctx, task.Next.RootId); e != nil {
			return false, e
		}
	}
	from, until := task.ValidFromHeight, task.ValidUntilHeight
	if task.Status == "RecoveryAuthorized" {
		if !bytes.Equal(task.RecoveryCertificate, m.Certificate) {
			return false, errors.New("recovery certificate changed")
		}
		from, until = task.RecoveryFromHeight, task.RecoveryUntilHeight
	}
	if (task.Status != "Authorized" && task.Status != "RecoveryAuthorized") || ctx.BlockHeight() < 1 || uint64(ctx.BlockHeight()) < from || uint64(ctx.BlockHeight()) > until {
		return false, errors.New("TSS activation outside authorization")
	}
	expected, e := manifest.Decode(task.Manifest)
	if e != nil {
		return false, e
	}
	expectedHash, e := expected.Digest()
	if e != nil {
		return false, e
	}
	var result maintenance.PublicContext
	var actual manifest.Manifest
	if task.Operation == "DKG" {
		c, err := dkg.DecodeActivation(m.Certificate)
		if err != nil {
			return false, err
		}
		result, e = maintenance.FromInitial(c)
		if e != nil {
			return false, e
		}
		actual = c.Manifest
	} else {
		var c maintenance.Certificate
		if e = maintenance.Decode(m.Certificate, &c, maintenance.MaxCertificateBytes); e != nil {
			return false, e
		}
		if _, e = c.Canonical(); e != nil {
			return false, e
		}
		oldRaw := ctx.KVStore(k.storeKey).Get(publicContextKey(task.WalletId))
		if len(oldRaw) == 0 || len(oldRaw) > 65536 {
			return false, errors.New("missing current TSS public context")
		}
		var old maintenance.PublicContext
		if e = maintenance.Decode(oldRaw, &old, 65536); e != nil {
			return false, e
		}
		a, err := maintenance.Digest(old)
		if err != nil {
			return false, err
		}
		b, err := maintenance.Digest(c.Old)
		if err != nil || a != b {
			return false, errors.New("stale TSS public context")
		}
		result = c.Next
		actual = c.Manifest
	}
	actualHash, e := actual.Digest()
	if e != nil || actualHash != expectedHash {
		return false, errors.New("certificate is for a different TSS task")
	}
	if result.NetworkID != TSSNetworkID(ctx.ChainID(), task.Next.BitcoinGenesis, task.WalletId) {
		return false, errors.New("TSS activation network mismatch")
	}
	current, exists, e := k.CurrentTSSCommittee(ctx, task.WalletId)
	if e != nil {
		return false, e
	}
	if (task.OldVersion == 0 && exists) || (task.OldVersion != 0 && (!exists || current.Version != task.OldVersion || !bytes.Equal(current.RootId, result.RootID[:]))) {
		return false, errors.New("TSS activation old version changed")
	}
	next := *task.Next
	next.Epoch = result.Epoch
	next.RootId = append([]byte(nil), result.RootID[:]...)
	next.Status = "Active"
	if e = next.Validate(); e != nil {
		return false, e
	}
	nextRaw, e := next.Marshal()
	if e != nil {
		return false, e
	}
	publicRaw, e := json.Marshal(result)
	if e != nil || len(publicRaw) > 65536 {
		return false, errors.New("TSS public context size")
	}
	task.Status = "Active"
	task.ActivationCertificate = append([]byte(nil), m.Certificate...)
	taskRaw, e := task.Marshal()
	if e != nil {
		return false, e
	}
	cache, write := ctx.CacheContext()
	kv := cache.KVStore(k.storeKey)
	lock := append([]byte("btc/tss/v1/active-task/"), task.WalletId...)
	if !bytes.Equal(kv.Get(lock), task.TaskId) {
		return false, errors.New("TSS activation lock mismatch")
	}
	kv.Set(tssCommitteeKey(false, task.WalletId), nextRaw)
	kv.Set(publicContextKey(task.WalletId), publicRaw)
	kv.Set(taskKey(task.TaskId), taskRaw)
	kv.Delete(tssCommitteeKey(true, task.WalletId))
	kv.Delete(lock)
	write()
	return false, nil
}
