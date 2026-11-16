package keeper

import (
	"bytes"
	storetypes "cosmossdk.io/store/types"
	"encoding/binary"
	"encoding/json"
	"errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"io"
)

type tssPublicRow struct{ Key, Value []byte }
type tssPublicSnapshot struct {
	Version uint32
	Rows    []tssPublicRow
}

var tssNamespace = []byte("btc/tss/v1/")

const maxTSSSnapshot = 64 << 20

func (k Keeper) exportTSSGenesis(ctx sdk.Context) (*types.TSSGenesis, error) {
	it := storetypes.KVStorePrefixIterator(ctx.KVStore(k.storeKey), tssNamespace)
	defer it.Close()
	snapshot := tssPublicSnapshot{Version: 1}
	var size int
	for ; it.Valid(); it.Next() {
		size += len(it.Key()) + len(it.Value())
		if size > maxTSSSnapshot || len(snapshot.Rows) >= 32768 {
			return nil, errors.New("TSS export capacity exceeded")
		}
		snapshot.Rows = append(snapshot.Rows, tssPublicRow{append([]byte(nil), it.Key()...), append([]byte(nil), it.Value()...)})
	}
	if len(snapshot.Rows) == 0 {
		return nil, nil
	}
	raw, e := json.Marshal(snapshot)
	if e != nil {
		return nil, e
	}
	if len(raw) > maxTSSSnapshot {
		return nil, errors.New("TSS snapshot exceeds capacity")
	}
	return &types.TSSGenesis{PublicSnapshot: raw}, nil
}
func (k Keeper) initTSSGenesis(ctx sdk.Context, g *types.TSSGenesis) error {
	if g == nil {
		return nil
	}
	if len(g.Tasks) != 0 || g.LastSequence != 0 || len(g.Committees) > 1 {
		return errors.New("invalid initial TSS genesis tasks/capacity")
	}
	if len(g.PublicSnapshot) == 0 {
		cache, write := ctx.CacheContext()
		for _, c := range g.Committees {
			if e := c.Validate(); e != nil {
				return e
			}
			if c.Status != "Uninitialized" || c.Version != 1 {
				return errors.New("initial TSS genesis committee required")
			}
			raw, e := c.Marshal()
			if e != nil {
				return e
			}
			cache.KVStore(k.storeKey).Set(tssCommitteeKey(true, c.WalletId), raw)
		}
		write()
		return nil
	}
	if len(g.Committees) != 0 {
		return errors.New("mixed TSS genesis formats")
	}
	if len(g.PublicSnapshot) > maxTSSSnapshot {
		return errors.New("TSS snapshot exceeds capacity")
	}
	var snapshot tssPublicSnapshot
	dec := json.NewDecoder(bytes.NewReader(g.PublicSnapshot))
	dec.DisallowUnknownFields()
	if e := dec.Decode(&snapshot); e != nil {
		return e
	}
	if dec.Decode(new(any)) != io.EOF {
		return errors.New("trailing TSS snapshot data")
	}
	if snapshot.Version != 1 || len(snapshot.Rows) > 32768 {
		return errors.New("unsupported TSS snapshot")
	}
	cache, write := ctx.CacheContext()
	kv := cache.KVStore(k.storeKey)
	var previous []byte
	for _, row := range snapshot.Rows {
		if !bytes.HasPrefix(row.Key, tssNamespace) || len(row.Key) > 128 || len(row.Value) == 0 || len(row.Value) > 256<<10 || bytes.Compare(previous, row.Key) >= 0 || kv.Has(row.Key) {
			return errors.New("invalid TSS snapshot row")
		}
		allowed := false
		for _, prefix := range []string{"current/", "pending/", "task/", "public/", "active-task/", "session/", "order/"} {
			if bytes.HasPrefix(row.Key, append(append([]byte(nil), tssNamespace...), []byte(prefix)...)) {
				allowed = true
			}
		}
		if bytes.Equal(row.Key, tssSequenceKey) {
			allowed = true
		}
		if !allowed {
			return errors.New("unknown TSS snapshot key")
		}
		kv.Set(row.Key, row.Value)
		previous = row.Key
	}
	if e := k.auditTSSSnapshot(cache, snapshot); e != nil {
		return e
	}
	write()
	return nil
}

// Replay into an isolated empty namespace, then require exact reconstructed rows.
// Restoring public state does not restore any node's private key material.
func (k Keeper) auditTSSSnapshot(ctx sdk.Context, snapshot tssPublicSnapshot) error {
	replay, _ := ctx.CacheContext()
	kv := replay.KVStore(k.storeKey)
	for _, row := range snapshot.Rows {
		kv.Delete(row.Key)
	}
	authority := authtypes.NewModuleAddress("gov").String()
	verifier := k.WithTSSAuthority(authority).WithTSSTaskVerifier(VerifyTSSManifest)
	source := ctx.KVStore(k.storeKey)
	var count uint64
	if b := source.Get(tssSequenceKey); b != nil {
		if len(b) != 8 {
			return errors.New("invalid TSS snapshot sequence")
		}
		count = binary.BigEndian.Uint64(b)
	}
	if count > 4096 {
		return errors.New("TSS snapshot task capacity")
	}
	for seq := uint64(1); seq <= count; seq++ {
		b := make([]byte, 8)
		binary.BigEndian.PutUint64(b, seq)
		id := source.Get(append([]byte("btc/tss/v1/order/"), b...))
		task, ok, e := k.TSSTask(ctx, id)
		if e != nil {
			return e
		}
		if !ok || task.Sequence != seq || task.Next == nil {
			return errors.New("invalid TSS snapshot task order")
		}
		if task.Status != "Authorized" && task.Status != "Active" && task.Status != "Cancelled" && task.Status != "RecoveryAuthorized" {
			return errors.New("unsupported TSS snapshot task state")
		}
		if task.ValidFromHeight > uint64(^uint64(0)>>1) {
			return errors.New("invalid TSS snapshot height")
		}
		at := replay.WithBlockHeight(int64(task.ValidFromHeight))
		if e = verifier.ProposeTSSConfig(at, types.MsgProposeTSSConfig{Authority: authority, Committee: task.Next, ExpectedVersion: task.OldVersion}); e != nil {
			return e
		}
		request := task
		request.Sequence = 0
		request.Status = ""
		request.ActivationCertificate = nil
		request.RecoveryFromHeight = 0
		request.RecoveryUntilHeight = 0
		request.RecoveryCertificate = nil
		request.RecoveryPriorStatus = ""
		if e = verifier.AuthorizeTSSCeremony(at, types.MsgAuthorizeTSSCeremony{Authority: authority, Task: &request}); e != nil {
			return e
		}
		activationCtx := at
		if task.RecoveryPriorStatus != "" {
			if task.RecoveryFromHeight > uint64(^uint64(0)>>1) {
				return errors.New("invalid recovery snapshot height")
			}
			if task.RecoveryPriorStatus == "Cancelled" {
				if _, e = verifier.CancelTSSCeremony(at, types.MsgCancelTSSCeremony{Authority: authority, TaskId: id}); e != nil {
					return e
				}
			} else if task.RecoveryPriorStatus != "Authorized" {
				return errors.New("invalid recovery prior status")
			}
			activationCtx = replay.WithBlockHeight(int64(task.RecoveryFromHeight))
			if e = verifier.AuthorizeTSSRecovery(activationCtx, types.MsgAuthorizeTSSRecovery{Authority: authority, TaskId: id, OriginalCertificate: task.RecoveryCertificate, ValidFromHeight: task.RecoveryFromHeight, ValidUntilHeight: task.RecoveryUntilHeight}); e != nil {
				return e
			}
		}
		if task.Status == "Active" {
			if _, e = verifier.SubmitTSSActivation(activationCtx, types.MsgSubmitTSSActivation{Sender: authority, TaskId: id, Certificate: task.ActivationCertificate}); e != nil {
				return e
			}
		} else if len(task.ActivationCertificate) != 0 {
			return errors.New("unauthorized snapshot certificate")
		}
		if task.Status == "Cancelled" {
			if _, e = verifier.CancelTSSCeremony(at, types.MsgCancelTSSCeremony{Authority: authority, TaskId: id}); e != nil {
				return e
			}
		}
	}
	for _, row := range snapshot.Rows {
		if !bytes.HasPrefix(row.Key, []byte("btc/tss/v1/pending/")) || kv.Has(row.Key) {
			continue
		}
		var c types.TSSCommittee
		if e := c.Unmarshal(row.Value); e != nil {
			return e
		}
		if c.Version == 0 {
			return errors.New("invalid pending snapshot version")
		}
		if e := verifier.ProposeTSSConfig(replay, types.MsgProposeTSSConfig{Authority: authority, Committee: &c, ExpectedVersion: c.Version - 1}); e != nil {
			return e
		}
	}
	regenerated, e := k.exportTSSGenesis(replay)
	if e != nil {
		return e
	}
	original, e := json.Marshal(snapshot)
	if e != nil {
		return e
	}
	if regenerated == nil || !bytes.Equal(regenerated.PublicSnapshot, original) {
		return errors.New("TSS snapshot indexes or public state mismatch")
	}
	return nil
}
