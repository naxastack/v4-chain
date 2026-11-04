package keeper

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/admission"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

var invalidCommittedBTCHeight = []byte("btc/host/v1/invalid-committed-material-height")
var ErrAdmissionHost = errors.New("Bitcoin admission host state unavailable")

// MarkCommittedAdmission never consults local readiness. A deterministic
// material failure gates only BTC evidence execution at this committed height.
func (k Keeper) MarkCommittedAdmission(ctx sdk.Context, msgs []sdk.Msg) error {
	_, _, err := k.ResolveAdmissionMaterial(ctx, msgs)
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrAdmissionHost) || errors.Is(err, types.ErrStateUnavailable) {
		return err
	}
	if markErr := k.markBTCPhase(ctx, invalidCommittedBTCHeight); markErr != nil {
		return markErr
	}
	return err
}
func (k Keeper) CheckCommittedAdmission(ctx sdk.Context) error {
	err := k.checkOtherBTCPhase(ctx, invalidCommittedBTCHeight)
	if errors.Is(err, types.ErrMixedBTCBlock) {
		return types.ErrInvalidEvidence
	}
	return err
}
func (k Keeper) MarkInvalidCommittedCreditScope(ctx sdk.Context) error {
	return k.markBTCPhase(ctx, invalidCommittedBTCHeight)
}

// ResolveAdmissionMaterial is deterministic and read-only. Its returned values
// own no SDK state. Local worker state must never enter this method.
func (k Keeper) ResolveAdmissionMaterial(ctx sdk.Context, msgs []sdk.Msg) (admission.AcceptedView, []admission.Need, error) {
	var view admission.AcceptedView
	var proofs []*types.MsgSubmitTxEvidence
	var credits []*types.MsgCreditDeposit
	headersSeen := false
	var total uint64
	for _, msg := range msgs {
		switch m := msg.(type) {
		case *types.MsgCreditDeposit:
			if m == nil {
				return view, nil, types.ErrInvalidCredit
			}
			credits = append(credits, m)
		case *types.MsgSubmitHeaders:
			headersSeen = true
		case *types.MsgSubmitTxEvidence:
			if m == nil {
				return view, nil, types.ErrInvalidEvidence
			}
			proofs = append(proofs, m)
			total += uint64(len(m.RawTx))
		}
	}
	if len(proofs) == 0 && len(credits) == 0 {
		return view, nil, nil
	}
	if headersSeen {
		return view, nil, types.ErrMixedBTCBlock
	}
	p, err := k.ModuleParams(ctx)
	if err != nil {
		return view, nil, errors.Join(ErrAdmissionHost, err)
	}
	budget := p.EffectiveAdmissionParams()
	if uint64(len(proofs)) > uint64(budget.MaxProofs) || total > budget.MaxRawTxTotal {
		return view, nil, types.ErrBudget
	}
	if !p.Enabled || !p.EffectiveEvidenceParams().Enabled {
		return view, nil, types.ErrEvidenceDisabled
	}
	h, err := k.evidenceHeaders(ctx)
	if err != nil {
		return view, nil, errors.Join(ErrAdmissionHost, err)
	}
	tip, err := h.AcceptedTip()
	if err != nil {
		return view, nil, errors.Join(ErrAdmissionHost, err)
	}
	cfg := types.EvidenceConfig()
	view = admission.AcceptedView{ChainID: ctx.ChainID(), Genesis: admission.Hash(cfg.Genesis), TipHash: admission.Hash(tip.Hash), TipHeight: uint64(tip.Height), Rule: cfg.RuleVersion}
	// Versioned, length-prefixed domain; unlike SDK height this stays stable across
	// ordinary blocks with an unchanged accepted header view.
	hash := sha256.New()
	hash.Write([]byte("naxa/btc-admission/view/v1"))
	var n [8]byte
	binary.BigEndian.PutUint64(n[:], uint64(len(view.ChainID)))
	hash.Write(n[:])
	hash.Write([]byte(view.ChainID))
	hash.Write(cfg.Genesis[:])
	hash.Write(tip.Hash[:])
	binary.BigEndian.PutUint64(n[:], view.TipHeight)
	hash.Write(n[:])
	binary.BigEndian.PutUint64(n[:], uint64(cfg.RuleVersion))
	hash.Write(n[:])
	copy(view.ViewID[:], hash.Sum(nil))
	needs := make([]admission.Need, 0, len(proofs))
	seen := make(map[admission.Ref]admission.Need)
	blocks := make(map[admission.Hash]struct{})
	candidates := make(map[evidence.Ref]evidence.Candidate)
	var needBytes uint64
	addCandidate := func(candidate evidence.Candidate) error {
		ref := candidate.Ref()
		raw := candidate.NonWitnessTx()
		need := admission.Need{Ref: admission.Ref{Genesis: admission.Hash(ref.Genesis), Block: admission.Hash(ref.BlockHash), TxID: admission.Hash(ref.TxID), Index: ref.TxIndex}, Digest: sha256.Sum256(raw), Size: uint32(len(raw))}
		if old, ok := seen[need.Ref]; ok {
			if old != need {
				return errors.New("conflicting non-witness contents")
			}
			return nil
		}
		seen[need.Ref] = need
		needs = append(needs, need)
		blocks[need.Ref.Block] = struct{}{}
		needBytes += uint64(len(raw))
		if uint64(len(needs)) > uint64(budget.MaxNeeds) || uint64(len(blocks)) > uint64(budget.MaxBlocks) || needBytes > budget.MaxRawTxTotal {
			return types.ErrBudget
		}
		return nil
	}
	for _, m := range proofs {
		if err = m.ValidateBasic(); err != nil {
			return view, nil, err
		}
		request, e := m.Core()
		if e != nil {
			return view, nil, e
		}
		candidate, e := evidence.VerifyInclusionAtView(request, h, cfg, p.EffectiveEvidenceParams().ConfirmationDepth)
		if e != nil {
			return view, nil, mapEvidenceError(e)
		}
		candidates[candidate.Ref()] = candidate
		if e := addCandidate(candidate); e != nil {
			return view, nil, e
		}
	}
	r := sdkReader{ctx.KVStore(k.storeKey)}
	load := func(ref evidence.Ref) (evidence.Candidate, error) {
		if c, ok := candidates[ref]; ok {
			return c, nil
		}
		c, found, e := evidence.LoadCandidate(r, h, cfg, ref)
		if e != nil {
			return c, e
		}
		if !found {
			return c, types.ErrCreditUnavailable
		}
		fresh, e := evidence.VerifyInclusionAtView(c.Request(), h, cfg, p.EffectiveEvidenceParams().ConfirmationDepth)
		if e != nil {
			return c, e
		}
		return fresh, nil
	}
	if len(credits) > 128 {
		return view, nil, types.ErrBudget
	}
	for _, m := range credits {
		if e := m.ValidateBasic(); e != nil {
			return view, nil, e
		}
		ref, prevs, e := m.CoreRefs()
		if e != nil {
			return view, nil, e
		}
		op := classification.Outpoint{Genesis: ref.Genesis, TxID: ref.TxID, Vout: m.Vout}
		old, found, e := issuance.GetCredit(r, op)
		if e != nil {
			return view, nil, e
		}
		if found && old.State == "committed" {
			continue
		}
		refs := append([]evidence.Ref{ref}, prevs...)
		for _, dep := range refs {
			c, e := load(dep)
			if e != nil {
				return view, nil, e
			}
			if e = addCandidate(c); e != nil {
				return view, nil, e
			}
		}
		spends, e := classification.FindKnownSpend(r, h, cfg, op)
		if e != nil {
			return view, nil, e
		}
		if len(refs)+len(spends) > 32 {
			return view, nil, types.ErrBudget
		}
		for _, s := range spends {
			c, e := load(s.Evidence)
			if e != nil {
				return view, nil, e
			}
			if e = addCandidate(c); e != nil {
				return view, nil, e
			}
		}
	}
	return view, needs, nil
}

// ValidateCreditDependencyScope forbids borrowing a new funding proof from a
// different SDK transaction in the same block. Already-known spend facts still
// become visible normally after a successful earlier SDK execution.
func (k Keeper) ValidateCreditDependencyScope(ctx sdk.Context, msgs []sdk.Msg) error {
	if e := types.ValidateCreditMessageOrder(msgs); e != nil {
		return e
	}
	supplied := map[evidence.Ref]bool{}
	for _, msg := range msgs {
		switch m := msg.(type) {
		case *types.MsgSubmitTxEvidence:
			req, e := m.Core()
			if e != nil {
				return e
			}
			h, e := k.evidenceHeaders(ctx)
			if e != nil {
				return e
			}
			p, e := k.ModuleParams(ctx)
			if e != nil {
				return e
			}
			c, e := evidence.VerifyInclusionAtView(req, h, types.EvidenceConfig(), p.EffectiveEvidenceParams().ConfirmationDepth)
			if e != nil {
				return e
			}
			supplied[c.Ref()] = true
		case *types.MsgCreditDeposit:
			ref, prevs, e := m.CoreRefs()
			if e != nil {
				return e
			}
			r := sdkReader{ctx.KVStore(k.storeKey)}
			old, ok, e := issuance.GetCredit(r, classification.Outpoint{Genesis: ref.Genesis, TxID: ref.TxID, Vout: m.Vout})
			if e != nil {
				return e
			}
			if ok && old.State == "committed" {
				continue
			}
			for _, dep := range append([]evidence.Ref{ref}, prevs...) {
				if supplied[dep] {
					continue
				}
				h, e := k.evidenceHeaders(ctx)
				if e != nil {
					return e
				}
				_, found, e := evidence.LoadCandidate(r, h, types.EvidenceConfig(), dep)
				if e != nil {
					return e
				}
				if !found {
					return types.ErrCreditUnavailable
				}
			}
		}
	}
	return nil
}
