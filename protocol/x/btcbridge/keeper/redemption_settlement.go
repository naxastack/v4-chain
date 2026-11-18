package keeper

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	manager "github.com/dydxprotocol/v4-chain/protocol/indexer/indexer_manager"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func reservedPaymentSpend(w interface{ Get([]byte) ([]byte, error) }, tx *wire.MsgTx, genesis chainhash.Hash) (bool, error) {
	_, plan, ok, e := redemption.ReservedPlan(w, tx.TxHash())
	if e != nil || !ok {
		return false, e
	}
	if len(plan.Inputs) == 0 || plan.Inputs[0].Outpoint.Genesis != genesis {
		return false, redemption.ErrState
	}
	var body bytes.Buffer
	if tx.SerializeNoWitness(&body) != nil || !bytes.Equal(body.Bytes(), plan.UnsignedTx) {
		return false, redemption.ErrState
	}
	allowed := map[classification.Outpoint]bool{}
	for _, u := range plan.Inputs {
		allowed[u.Outpoint] = true
	}
	for _, in := range tx.TxIn {
		op := classification.Outpoint{Genesis: genesis, TxID: in.PreviousOutPoint.Hash, Vout: in.PreviousOutPoint.Index}
		_, known, e := issuance.GetSource(w, op)
		if e != nil {
			return false, e
		}
		if known && !allowed[op] {
			return false, nil
		}
	}
	return true, nil
}
func (k Keeper) displaceRemovedHeaders(ctx sdk.Context, removed []chainhash.Hash, eventChanges ...*btcEventChanges) error {
	w := sdkWriter{sdkReader{ctx.KVStore(k.storeKey)}}
	for _, block := range removed {
		var ids [][32]byte
		if e := w.ForEach(redemption.InclusionBlockPrefix(block), func(key, _ []byte) error {
			id, e := redemption.PermitFromInclusionBlockKey(block, key)
			if e != nil {
				return e
			}
			ids = append(ids, id)
			return nil
		}); e != nil {
			return e
		}
		for _, id := range ids {
			permit, found, e := redemption.GetPermitByID(w, id)
			if e != nil {
				return e
			}
			if found {
				if e = k.watchBTCWithdrawal(ctx, changeSet(eventChanges), permit.RequestID); e != nil {
					return e
				}
				if changes := changeSet(eventChanges); changes != nil {
					in, included, err := redemption.GetInclusion(w, id)
					if err != nil {
						return err
					}
					_, settled, err := redemption.GetSettlement(w, id)
					if err != nil {
						return err
					}
					if included && !settled && in.Ref.BlockHash == block {
						before, err := k.btcWithdrawal(ctx, permit.RequestID)
						if err != nil {
							return err
						}
						before.Transition = "Included"
						before.IncludedOnly = true
						before.BlockHash = block.String()
						before.Txid = btcHash(in.TxID[:])
						changes.withdrawals[permit.RequestID] = manager.GetBytes(before)
					}
				}
			}
			if e := redemption.Displace(w, id, block, func(op classification.Outpoint) error {
				if e := k.watchBTCDeposit(ctx, changeSet(eventChanges), op); e != nil {
					return e
				}
				return issuance.ReleaseControlledChange(w, op, "settlement_displaced")
			}); e != nil {
				return e
			}
		}
	}
	count, e := redemption.DisplacedCount(w)
	if e != nil {
		return e
	}
	return issuance.ReconcileSettlementPause(w, count)
}
func (k Keeper) WithdrawalSettlementPhase(ctx sdk.Context, permit [32]byte) (string, error) {
	h, e := k.evidenceHeaders(ctx)
	if e != nil {
		return "", e
	}
	tip, e := h.AcceptedTip()
	if e != nil {
		return "", e
	}
	params, e := k.ModuleParams(ctx)
	if e != nil {
		return "", e
	}
	return redemption.Phase(sdkReader{ctx.KVStore(k.storeKey)}, permit, func(hash chainhash.Hash) bool {
		head, e := h.Lookup(hash)
		return e == nil && head.Ready && head.Canonical
	}, tip.Height, params.EffectiveEvidenceParams().ConfirmationDepth)
}

// SettleWithdrawalPayment records inclusion below the configured depth and settles once at that depth.
// It does not consult the withdrawal enable flag: a historical permit remains payable.
func (m msgServer) SettleWithdrawalPayment(goCtx context.Context, msg *types.MsgSettleWithdrawalPayment) (*types.MsgSettleWithdrawalPaymentResponse, error) {
	started := time.Now()
	if msg == nil {
		return nil, redemption.ErrInvalid
	}
	if e := msg.ValidateBasic(); e != nil {
		return nil, e
	}
	var permit [32]byte
	var block chainhash.Hash
	copy(permit[:], msg.PermitId)
	copy(block[:], msg.BlockHash)
	path := make([]chainhash.Hash, len(msg.MerkleSiblings))
	for i, sibling := range msg.MerkleSiblings {
		copy(path[i][:], sibling)
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	if ctx.BlockHeight() < 1 {
		return nil, redemption.ErrInvalid
	}
	params, e := m.ModuleParams(ctx)
	if e != nil {
		return nil, e
	}
	depth := params.EffectiveEvidenceParams().ConfirmationDepth
	if depth == 0 {
		return nil, redemption.ErrState
	}
	ctx.GasMeter().ConsumeGas(30000+uint64(len(msg.RawTx))*10+uint64(len(path))*1000, "Bitcoin withdrawal settlement")
	cache, commit := ctx.CacheContext()
	changes, eventErr := m.newBTCEventChanges(cache, false)
	if eventErr != nil {
		return nil, eventErr
	}
	if changes != nil {
		eventPermit, ok, err := redemption.GetPermitByID(sdkReader{btcEventContext(cache).KVStore(m.storeKey)}, permit)
		if err != nil {
			return nil, err
		}
		if ok {
			if eventErr = m.watchBTCWithdrawal(cache, changes, eventPermit.RequestID); eventErr != nil {
				return nil, eventErr
			}
		}
	}

	headers, e := m.evidenceHeaders(cache)
	if e != nil {
		return nil, e
	}
	if m.redemptionBank == nil {
		return nil, redemption.ErrDisabled
	}
	writer := sdkWriter{sdkReader{cache.KVStore(m.storeKey)}}
	result, e := redemption.Settle(writer, headers, redemption.SettleRequest{PermitID: permit, Raw: msg.RawTx, Proof: evidence.Request{BlockHash: block, TxIndex: msg.TxIndex, Siblings: path}, Depth: depth, Height: uint64(cache.BlockHeight())}, redemption.SettleEffects{
		Spend: func(u redemption.UTXO) error {
			if err := m.watchBTCDeposit(cache, changes, u.Outpoint); err != nil {
				return err
			}
			return issuance.ApplyAuthorizedInputSpend(writer, u.Outpoint, int64(u.AmountSat))
		},
		Change: func(op classification.Outpoint, n uint64) error {
			if err := m.watchBTCDeposit(cache, changes, op); err != nil {
				return err
			}
			return issuance.RegisterControlledChange(writer, op, int64(n), uint64(cache.BlockHeight()))
		},
		Burn: func(n uint64) error {
			if e := issuance.ReduceLockedSupply(writer, int64(n), uint64(cache.BlockHeight())); e != nil {
				return e
			}
			return m.redemptionBank.BurnLockedWithdrawal(types.ContextWithSettlementBurn(cache, n), n)
		},
		Restore: func(op classification.Outpoint, n uint64) (bool, error) {
			if err := m.watchBTCDeposit(cache, changes, op); err != nil {
				return false, err
			}
			spent, e := classification.FindKnownSpend(writer, headers, types.EvidenceConfig(), op)
			if e != nil {
				return false, e
			}
			if len(spent) > 0 {
				return true, nil
			}
			if _, reserved, e := redemption.GetReservation(writer, op); e != nil || reserved {
				return reserved, e
			}
			source, ok, e := issuance.GetSource(writer, op)
			if e != nil {
				return false, e
			}
			if !ok || source.Reason != "change" || source.AmountSat != int64(n) {
				return true, nil
			}
			if source.Active {
				return false, nil
			}
			return false, issuance.RestoreControlledChange(writer, op)
		},
	})
	if e != nil {
		cache.Logger().Error("withdrawal settlement rejected", "permit", hex.EncodeToString(permit[:]), "error_class", e.Error(), "elapsed_ms", time.Since(started).Milliseconds())
		if errors.Is(e, evidence.ErrProof) || errors.Is(e, evidence.ErrNotCurrent) || errors.Is(e, evidence.ErrConflict) || errors.Is(e, evidence.ErrConfig) {
			return nil, mapEvidenceError(e)
		}
		return nil, e
	}
	count, e := redemption.DisplacedCount(writer)
	// Persist the mature proof and its output/spend projection in this same
	// cache. Change can then be selected or snapshotted without another tx.
	// Preserve an existing inclusion candidate if only its witness differs;
	// the core already verified the payment signature against the exact plan.
	if result.Inclusion.Ref.TxID != (chainhash.Hash{}) && !result.IncludedOnly {
		candidate, found, err := evidence.LoadCandidate(writer, headers, types.EvidenceConfig(), result.Inclusion.Ref)
		if err != nil {
			return nil, mapEvidenceError(err)
		}
		if !found {
			candidate, err = evidence.Verify(evidence.Request{Genesis: result.Inclusion.Ref.Genesis, BlockHash: block, TxIndex: msg.TxIndex, Siblings: path, RawTx: msg.RawTx, RuleVersion: 1}, headers, types.EvidenceConfig())
			if err != nil {
				return nil, mapEvidenceError(err)
			}
			if _, err = evidence.StoreCandidate(writer, candidate, params.EffectiveEvidenceParams().Limits()); err != nil {
				return nil, mapEvidenceError(err)
			}
		}
		if err = m.ApplyEvidenceEffects(cache, candidate, params, changes); err != nil {
			return nil, err
		}
	}
	if e != nil {
		return nil, e
	}
	if e = issuance.ReconcileSettlementPause(writer, count); e != nil {
		return nil, e
	}
	if eventErr = m.flushBTCEvents(cache, changes); eventErr != nil {
		return nil, eventErr
	}
	commit()
	txid := result.Settlement.TxID
	if txid == ([32]byte{}) {
		txid = result.Inclusion.TxID
	}
	ctx.EventManager().EmitEvent(sdk.NewEvent("btc_withdrawal_settlement", sdk.NewAttribute("permit", hex.EncodeToString(permit[:])), sdk.NewAttribute("txid", hex.EncodeToString(txid[:])), sdk.NewAttribute("included_only", boolAttr(result.IncludedOnly)), sdk.NewAttribute("displaced", boolAttr(result.Settlement.Displaced))))
	ctx.Logger().Info("withdrawal settlement recorded", "permit", hex.EncodeToString(permit[:]), "txid", hex.EncodeToString(txid[:]), "included_only", result.IncludedOnly, "elapsed_ms", time.Since(started).Milliseconds())
	return &types.MsgSettleWithdrawalPaymentResponse{IncludedOnly: result.IncludedOnly, Displaced: result.Settlement.Displaced}, nil
}
func boolAttr(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// Settled inputs are terminal even if their Bitcoin payment is displaced.
// A conflicting spend of a still-reserved input must also remain isolated;
// ordinary deposit reorg recovery must not undo that withdrawal obligation.
func protectedWithdrawalSource(w interface{ Get([]byte) ([]byte, error) }, source issuance.Source) (bool, error) {
	if source.Reason == "authorized_spend" || source.Reason == "change" {
		return true, nil
	}
	if source.Reason != "known_spent" {
		return false, nil
	}
	_, reserved, err := redemption.GetReservation(w, source.Outpoint)
	return reserved, err
}
