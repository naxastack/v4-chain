package keeper

import (
	"encoding/json"

	storetypes "cosmossdk.io/store/types"
	"github.com/btcsuite/btcd/blockchain"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

var sourceCursorKey = []byte(issuance.Prefix + "reconcile_cursor")

func (k Keeper) observeControlledSources(ctx sdk.Context, c evidence.Candidate, eventChanges ...*btcEventChanges) error {
	tx, e := parseCandidate(c)
	if e != nil {
		return e
	}
	if blockchain.IsCoinBaseTx(tx) {
		return nil
	}
	h, e := k.evidenceHeaders(ctx)
	if e != nil {
		return e
	}
	reg, e := k.committedRegistry(ctx, h)
	if e != nil {
		// A disabled registry has no custody domain; header/evidence-only mode remains usable.
		p, pe := k.ModuleParams(ctx)
		if pe != nil {
			return pe
		}
		if !p.EffectiveIssuanceParams().Enabled {
			return nil
		}
		return e
	}
	w := sdkWriter{sdkReader{ctx.KVStore(k.storeKey)}}
	restored := false
	for i, out := range tx.TxOut {
		controlled, e := reg.Controlled(out.PkScript)
		if e != nil {
			return e
		}
		if !controlled || out.Value <= 0 {
			continue
		}
		if skip, e := redemption.IsReservedChange(w, c.Ref().TxID, uint32(i)); e != nil || skip {
			if e != nil {
				return e
			}
			continue
		}
		op := classification.Outpoint{Genesis: c.Ref().Genesis, TxID: c.Ref().TxID, Vout: uint32(i)}
		if e = k.watchBTCDeposit(ctx, changeSet(eventChanges), op); e != nil {
			return e
		}
		old, found, e := issuance.GetSource(w, op)
		if e != nil {
			return e
		}
		if found {
			protected, err := protectedWithdrawalSource(w, old)
			if err != nil {
				return err
			}
			if protected {
				continue
			}
		}
		spends, e := classification.FindKnownSpend(w, h, types.EvidenceConfig(), op)
		if e != nil {
			return e
		}
		if len(spends) > 0 {
			if e = issuance.InvalidateSource(w, op, "known_spent"); e != nil {
				return e
			}
			continue
		}
		if found {
			if !old.Active {
				if e = issuance.RestoreSource(w, op); e != nil {
					return e
				}
				restored = true
			}
			continue
		}
		height, e := btcExecutionHeight(ctx)
		if e != nil {
			return e
		}
		if e = issuance.ObserveSource(w, issuance.Source{Outpoint: op, AmountSat: out.Value, Active: true, Restricted: true, ObservedAt: height}); e != nil {
			return e
		}
	}
	if restored {
		return k.ensureSourceReconcile(ctx)
	}
	return nil
}

// A new canonical position can restore value after the fork's original scan
// finished. Recheck the inventory before clearing its safety pause, without
// restarting a scan which is already making bounded progress.
func (k Keeper) ensureSourceReconcile(ctx sdk.Context) error {
	s, e := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	if e != nil || s.Reconciling {
		return e
	}
	return k.startSourceReconcile(ctx)
}

func (k Keeper) startSourceReconcile(ctx sdk.Context) error {
	w := sdkWriter{sdkReader{ctx.KVStore(k.storeKey)}}
	if e := issuance.SetReconcileFence(w, true); e != nil {
		return e
	}
	ctx.KVStore(k.storeKey).Delete(sourceCursorKey)
	return nil
}

// ReconcileSources performs at most 128 source checks per block. A fence remains
// until every source has been reconciled against deterministic accepted headers.
func (k Keeper) ReconcileSources(ctx sdk.Context) error {
	cache, commit := ctx.CacheContext()
	changes, e := k.newBTCEventChanges(cache, true)
	if e != nil {
		return e
	}
	if e = k.reconcileSources(cache, changes); e != nil {
		return e
	}
	if e = k.flushBTCEvents(cache, changes); e != nil {
		return e
	}
	commit()
	return nil
}
func (k Keeper) reconcileSources(ctx sdk.Context, changes *btcEventChanges) error {
	store := ctx.KVStore(k.storeKey)
	w := sdkWriter{sdkReader{store}}
	summary, e := issuance.Summary(w)
	if e != nil || !summary.Reconciling {
		return e
	}
	h, e := k.evidenceHeaders(ctx)
	if e != nil {
		return e
	}
	tip, e := h.AcceptedTip()
	if e != nil {
		return e
	}
	if !tip.Ready {
		return nil
	}
	prefix := []byte(issuance.Prefix + "source/")
	start := store.Get(sourceCursorKey)
	if len(start) == 0 {
		start = prefix
	} else {
		start = append(append([]byte(nil), start...), 0)
	}
	it := store.Iterator(start, storetypes.PrefixEndBytes(prefix))
	type item struct {
		key    []byte
		source issuance.Source
	}
	var items []item
	for ; it.Valid() && len(items) < 128; it.Next() {
		var source issuance.Source
		if len(it.Value()) > 1<<20 || json.Unmarshal(it.Value(), &source) != nil {
			it.Close()
			return types.ErrStateUnavailable
		}
		items = append(items, item{append([]byte(nil), it.Key()...), source})
	}
	more := it.Valid()
	if e := it.Close(); e != nil {
		return e
	}
	for _, x := range items {
		ctx.GasMeter().ConsumeGas(15000, "Bitcoin source reconciliation")
		if e = k.watchBTCDeposit(ctx, changes, x.source.Outpoint); e != nil {
			return e
		}
		protected, err := protectedWithdrawalSource(w, x.source)
		if err != nil {
			return err
		}
		if protected {
			continue
		}
		out, found, e := classification.LoadOutput(w, x.source.Outpoint)
		if e != nil {
			return e
		}
		if !found {
			return types.ErrStateUnavailable
		}
		active := false
		for _, pos := range out.Positions {
			head, e := h.Lookup(pos.Evidence.BlockHash)
			if e != nil {
				return e
			}
			if head.Canonical && head.Ready && tip.Height >= head.Height && uint64(tip.Height)-uint64(head.Height)+1 >= 2 {
				active = true
				break
			}
		}
		spends, e := classification.FindKnownSpend(w, h, types.EvidenceConfig(), x.source.Outpoint)
		if e != nil {
			return e
		}
		if len(spends) > 0 {
			e = issuance.InvalidateSource(w, x.source.Outpoint, "known_spent")
		} else if !active {
			e = issuance.InvalidateSource(w, x.source.Outpoint, "orphaned")
		} else if !x.source.Active {
			e = issuance.RestoreSource(w, x.source.Outpoint)
		}
		if e != nil {
			return e
		}
	}
	if more && len(items) > 0 {
		store.Set(sourceCursorKey, items[len(items)-1].key)
		return nil
	}
	store.Delete(sourceCursorKey)
	return issuance.FinishReconcile(w)
}
