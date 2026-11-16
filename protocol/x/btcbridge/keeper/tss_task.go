package keeper

import (
	"bytes"
	"encoding/binary"
	"errors"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func (k Keeper) WithTSSTaskVerifier(v func(string, types.TSSCeremony) error) Keeper {
	k.tssTaskVerifier = v
	return k
}
func taskKey(id []byte) []byte { return append([]byte("btc/tss/v1/task/"), id...) }

var tssSequenceKey = []byte("btc/tss/v1/sequence")

func (k Keeper) TSSTask(ctx sdk.Context, id []byte) (types.TSSCeremony, bool, error) {
	var t types.TSSCeremony
	if len(id) != 32 {
		return t, false, errors.New("invalid TSS task id")
	}
	raw := ctx.KVStore(k.storeKey).Get(taskKey(id))
	if raw == nil {
		return t, false, nil
	}
	if len(raw) > 256<<10 {
		return t, false, errors.New("oversize TSS task state")
	}
	if e := t.Unmarshal(raw); e != nil {
		return t, false, e
	}
	if !bytes.Equal(t.TaskId, id) || t.Sequence == 0 {
		return t, false, errors.New("invalid TSS task record")
	}
	return t, true, nil
}
func (k Keeper) AuthorizeTSSCeremony(ctx sdk.Context, m types.MsgAuthorizeTSSCeremony) error {
	if k.tssAuthority == "" || m.Authority != k.tssAuthority || k.tssTaskVerifier == nil {
		return errors.New("TSS authority and protocol verifier required")
	}
	if e := m.ValidateBasic(); e != nil {
		return e
	}
	t := *m.Task
	if ctx.BlockHeight() < 1 || t.ValidUntilHeight < uint64(ctx.BlockHeight()) {
		return errors.New("expired TSS authorization")
	}
	if _, ok, e := k.TSSTask(ctx, t.TaskId); e != nil {
		return e
	} else if ok {
		return errors.New("TSS task already exists")
	}
	next, ok, e := k.PendingTSSCommittee(ctx, t.WalletId)
	if e != nil {
		return e
	}
	a, ae := next.Marshal()
	bnext, be := t.Next.Marshal()
	if !ok || ae != nil || be != nil || !bytes.Equal(a, bnext) {
		return errors.New("TSS candidate mismatch")
	}
	if e = k.tssTaskVerifier(ctx.ChainID(), t); e != nil {
		return e
	}
	old, exists, err := k.CurrentTSSCommittee(ctx, t.WalletId)
	if err != nil {
		return err
	}
	mf, err := manifest.Decode(t.Manifest)
	if err != nil {
		return err
	}
	if exists {
		if err = k.CheckUnsignedRoot(ctx, old.RootId); err != nil {
			return err
		}
	}
	if t.Operation == "DKG" {
		if exists || t.OldVersion != 0 {
			return errors.New("TSS root already exists")
		}
	} else {
		if !exists || old.Status != "Active" || old.Version != t.OldVersion || mf.OldEpoch != old.Epoch || len(mf.Old.Members) != len(old.Members) || mf.Old.RequiredSigners != uint16(old.RequiredSigners) {
			return errors.New("stale TSS old committee")
		}
		for i, p := range old.Members {
			n := mf.Old.Members[i]
			if n.NodeID != p.NodeId || uint32(n.Slot) != p.Slot || n.PeerID != p.PeerId || !bytes.Equal(n.IdentityPublic[:], p.IdentityPublic) || !bytes.Equal(n.DKGAuthPublic, p.DkgAuthPublic) {
				return errors.New("TSS old identity mismatch")
			}
		}
	}
	cache, write := ctx.CacheContext()
	kv := cache.KVStore(k.storeKey)
	lock := append([]byte("btc/tss/v1/active-task/"), t.WalletId...)
	if kv.Has(lock) {
		return errors.New("TSS wallet already has an authorized task")
	}
	session := append([]byte("btc/tss/v1/session/"), t.SessionId...)
	if kv.Has(session) {
		return errors.New("TSS session reused")
	}
	var sequence uint64
	if raw := kv.Get(tssSequenceKey); raw != nil {
		if len(raw) != 8 {
			return errors.New("invalid TSS sequence")
		}
		sequence = binary.BigEndian.Uint64(raw)
	}
	if sequence >= 4096 {
		return errors.New("TSS task capacity reached")
	}
	sequence++
	t.Sequence = sequence
	t.Status = "Authorized"
	raw, e := t.Marshal()
	if e != nil {
		return e
	}
	if len(raw) > 256<<10 {
		return errors.New("oversize TSS task")
	}
	b := make([]byte, 8)
	binary.BigEndian.PutUint64(b, sequence)
	kv.Set(taskKey(t.TaskId), raw)
	kv.Set(tssSequenceKey, b)
	kv.Set(append([]byte("btc/tss/v1/order/"), b...), t.TaskId)
	kv.Set(session, t.TaskId)
	kv.Set(lock, t.TaskId)
	write()
	return nil
}
