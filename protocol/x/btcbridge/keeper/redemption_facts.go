package keeper

import (
	"bytes"
	"crypto/sha256"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func (k Keeper) CheckRedemptionFence(ctx sdk.Context) error {
	p, e := k.ModuleParams(ctx)
	if e != nil {
		return e
	}
	if !p.Enabled || !p.EffectiveWithdrawalParams().Enabled || !p.EffectiveIssuanceParams().Enabled || k.redemptionBank == nil {
		return redemption.ErrDisabled
	}
	if e = k.ValidateAssetBinding(ctx, p.EffectiveIssuanceParams().Core()); e != nil {
		return e
	}
	ap, ok := k.assets.GetAssetPolicy(ctx, p.EffectiveIssuanceParams().AssetId)
	if !ok || !ap.WithdrawalsEnabled {
		return redemption.ErrDisabled
	}
	h, e := k.evidenceHeaders(ctx)
	if e != nil {
		return e
	}
	tip, e := h.AcceptedTip()
	if e != nil {
		return e
	}
	if !tip.Ready || !tip.Canonical {
		return redemption.ErrState
	}
	sum, e := issuance.Summary(sdkReader{ctx.KVStore(k.storeKey)})
	if e != nil {
		return e
	}
	if sum.Paused || sum.Reconciling || sum.DeficitSat != 0 {
		return issuance.ErrPaused
	}
	supply, e := k.bank.SupplySat(ctx)
	if e != nil {
		return e
	}
	if supply != sum.SupplySat {
		return redemption.ErrState
	}
	return nil
}
func (k Keeper) checkWithdrawalDestination(ctx sdk.Context, script []byte) error {
	h, e := k.evidenceHeaders(ctx)
	if e != nil {
		return e
	}
	reg, e := k.committedRegistry(ctx, h)
	if e != nil {
		return e
	}
	yes, e := reg.Controlled(script)
	if e != nil {
		return e
	}
	if yes {
		return redemption.ErrInvalid
	}
	return nil
}
func (k Keeper) ResolveSpendableUTXO(ctx sdk.Context, op classification.Outpoint) (redemption.UTXO, error) {
	var out redemption.UTXO
	w := sdkReader{ctx.KVStore(k.storeKey)}
	source, ok, e := issuance.GetSource(w, op)
	if e != nil {
		return out, e
	}
	if !ok || !source.Active || source.Restricted {
		return out, redemption.ErrInvalid
	}
	change := source.Reason == "change"
	if change {
		if source.Credited {
			return out, redemption.ErrInvalid
		}
	} else if !source.Credited {
		return out, redemption.ErrInvalid
	}
	if !change {
		cr, ok, e := issuance.GetCredit(w, op)
		if e != nil {
			return out, e
		}
		if !ok || cr.State != "committed" || cr.Plan.AmountSat != source.AmountSat {
			return out, redemption.ErrState
		}
	}
	h, e := k.evidenceHeaders(ctx)
	if e != nil {
		return out, e
	}
	ref, e := k.withdrawalCanonicalRef(ctx, op)
	if e != nil {
		return out, e
	}
	head, e := h.Lookup(ref.BlockHash)
	if e != nil {
		return out, e
	}
	tip, e := h.AcceptedTip()
	if e != nil {
		return out, e
	}
	params, e := k.ModuleParams(ctx)
	if e != nil {
		return out, e
	}
	if !head.Ready || !head.Canonical || !tip.Ready || !tip.Canonical || tip.Height < head.Height || tip.Height-head.Height+1 < params.EffectiveEvidenceParams().ConfirmationDepth {
		return out, redemption.ErrInvalid
	}
	cand, ok, e := evidence.LoadCandidate(w, h, types.EvidenceConfig(), ref)
	if e != nil {
		return out, e
	}
	if !ok {
		return out, redemption.ErrState
	}
	tx, e := parseCandidate(cand)
	if e != nil {
		return out, e
	}
	if int(op.Vout) >= len(tx.TxOut) || tx.TxHash() != op.TxID {
		return out, redemption.ErrState
	}
	v := tx.TxOut[op.Vout]
	if v.Value != source.AmountSat || !redemption.P2TR(v.PkScript) {
		return out, redemption.ErrInvalid
	}
	spent, e := classification.FindKnownSpend(w, h, types.EvidenceConfig(), op)
	if e != nil {
		return out, e
	}
	if len(spent) > 0 {
		return out, redemption.ErrConflict
	}
	binding, e := registry.LookupDerived(newSDKStore(ctx, k.storeKey, true), v.PkScript)
	if e != nil {
		return out, e
	}
	if binding == nil || binding.Registration == nil || len(binding.RootID) != 32 || len(binding.WalletID) != 32 {
		return out, redemption.ErrInvalid
	}
	root, e := k.LoadActiveAddressRoot(ctx, binding.WalletID, binding.RootID)
	if e != nil {
		return out, e
	}
	script, e := (TSSPublicAddressDeriver{}).Derive(root, binding.Path)
	if e != nil {
		return out, e
	}
	if !bytes.Equal(script, v.PkScript) {
		return out, redemption.ErrState
	}
	out = redemption.UTXO{Outpoint: op, AmountSat: uint64(v.Value), Script: bytes.Clone(v.PkScript), Path: append([]uint32(nil), binding.Path...), Epoch: root.Epoch, Ref: ref}
	committee, ok, e := k.CurrentTSSCommittee(ctx, binding.WalletID)
	if e != nil {
		return out, e
	}
	if !ok {
		return out, redemption.ErrState
	}
	cb, e := committee.Marshal()
	if e != nil {
		return out, e
	}
	out.CommitteeHash = sha256.Sum256(cb)
	copy(out.RootID[:], binding.RootID)
	copy(out.WalletID[:], binding.WalletID)
	return out, nil
}

// withdrawalCanonicalRef selects a current authenticated position. A credit's
// original inclusion is immutable audit history and may have become orphaned.
func (k Keeper) withdrawalCanonicalRef(ctx sdk.Context, op classification.Outpoint) (evidence.Ref, error) {
	var out evidence.Ref
	w := sdkReader{ctx.KVStore(k.storeKey)}
	fact, ok, e := classification.LoadOutput(w, op)
	if e != nil {
		return out, e
	}
	if !ok {
		return out, redemption.ErrState
	}
	h, e := k.evidenceHeaders(ctx)
	if e != nil {
		return out, e
	}
	tip, e := h.AcceptedTip()
	if e != nil {
		return out, e
	}
	params, e := k.ModuleParams(ctx)
	if e != nil {
		return out, e
	}
	var bestHeight uint32
	found := false
	for _, pos := range fact.Positions {
		head, e := h.Lookup(pos.Evidence.BlockHash)
		if e != nil {
			return out, e
		}
		if !head.Ready || !head.Canonical || !tip.Ready || !tip.Canonical || tip.Height < head.Height || tip.Height-head.Height+1 < params.EffectiveEvidenceParams().ConfirmationDepth {
			continue
		}
		_, ok, e := evidence.LoadCandidate(w, h, types.EvidenceConfig(), pos.Evidence)
		if e != nil {
			return out, e
		}
		if !ok {
			return out, redemption.ErrState
		}
		if !found || head.Height < bestHeight || (head.Height == bestHeight && pos.Evidence.TxIndex < out.TxIndex) {
			out = pos.Evidence
			bestHeight = head.Height
			found = true
		}
	}
	if !found {
		return out, redemption.ErrInvalid
	}
	return out, nil
}
