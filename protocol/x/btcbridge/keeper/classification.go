package keeper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/wire"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// minimumDepositSat is the existing rule-1 classification minimum.
const minimumDepositSat int64 = 1000

func parseCandidate(c evidence.Candidate) (*wire.MsgTx, error) {
	var tx wire.MsgTx
	r := bytes.NewReader(c.NonWitnessTx())
	if tx.Deserialize(r) != nil || r.Len() != 0 {
		return nil, types.ErrInvalidEvidence
	}
	return &tx, nil
}
func (k Keeper) registryClassificationSnapshot(ctx sdk.Context, h evidenceHeaderView) (classification.RegistrySnapshot, error) {
	var out classification.RegistrySnapshot
	store := newSDKStore(ctx, k.storeKey, true)
	// Settings deliberately omits manifests and Capture hides pending mappings.
	// The bounded, audited export is the existing internal complete-control view.
	data, e := registry.Export(store)
	if e != nil {
		return out, e
	}
	var manifest struct {
		Config  registry.Config
		Records []registry.Record
	}
	if json.Unmarshal(data, &manifest) != nil {
		return out, types.ErrRegistryState
	}
	cfg := manifest.Config
	if !cfg.Enabled || cfg.ChainID != ctx.ChainID() {
		return out, types.ErrRegistryState
	}
	byOwner := map[string]registry.Record{}
	for _, r := range manifest.Records {
		byOwner[r.Entry.Recipient] = r
	}
	out.Complete = true
	out.ControlScripts = cfg.ControlScripts
	for _, entry := range cfg.Entries {
		binding := classification.Binding{Script: entry.Script, Recipient: entry.Recipient}
		if r, ok := byOwner[entry.Recipient]; ok && r.Registration != nil {
			binding.Registered = true
		}
		out.Bindings = append(out.Bindings, binding)
	}
	return out, nil
}

// ResolveClassificationFacts reads deterministic SDK state only. Every ref used
// for credit must also participate in D13's actual-block proposal admission.
func (k Keeper) ResolveClassificationFacts(ctx sdk.Context, ref evidence.Ref, prevs []evidence.Ref) (classification.Result, classification.Context, []evidence.Ref, error) {
	var out classification.Result
	var facts classification.Context
	var deps []evidence.Ref
	p, e := k.ModuleParams(ctx)
	if e != nil {
		return out, facts, nil, e
	}
	h, e := k.evidenceHeaders(ctx)
	if e != nil {
		return out, facts, nil, e
	}
	tip, e := h.AcceptedTip()
	if e != nil {
		return out, facts, nil, e
	}
	store := newSDKStore(ctx, k.storeKey, true)
	var tx *wire.MsgTx
	e = store.View(func(r kv.Reader) error {
		c, found, e := evidence.LoadCandidate(r, h, types.EvidenceConfig(), ref)
		if e != nil {
			return e
		}
		if !found {
			return types.ErrCreditUnavailable
		}
		head, e := h.Lookup(ref.BlockHash)
		if e != nil {
			return e
		}
		if !p.Enabled || !head.Ready || !head.Canonical || !tip.Ready || !tip.Canonical {
			return types.ErrCreditUnavailable
		}
		tx, e = parseCandidate(c)
		if e != nil {
			return e
		}
		ip := p.EffectiveIssuanceParams()
		facts = classification.Context{Genesis: ref.Genesis, RuleVersion: 1, Position: evidence.Position{BlockHash: ref.BlockHash, Height: c.Height(), TxIndex: ref.TxIndex}, TipHeight: tip.Height, MinConfirmations: p.EffectiveEvidenceParams().ConfirmationDepth, MinimumSat: minimumDepositSat, Limits: ip.ClassificationLimits()}
		deps = append(deps, ref)
		if len(prevs) != 0 && len(prevs) != len(tx.TxIn) {
			return types.ErrInvalidCredit
		}
		if len(prevs) > 0 && blockchain.IsCoinBaseTx(tx) {
			return types.ErrInvalidCredit
		}
		for i, pr := range prevs {
			prev := tx.TxIn[i].PreviousOutPoint
			if pr.TxID != prev.Hash || pr.Genesis != ref.Genesis {
				return types.ErrInvalidCredit
			}
			pc, found, e := evidence.LoadCandidate(r, h, types.EvidenceConfig(), pr)
			if e != nil {
				return e
			}
			if !found {
				facts.Inputs = nil
				return nil
			}
			output, e := evidence.ResolveOutput(r, h, types.EvidenceConfig(), pr, prev.Index, facts.Position)
			if e != nil {
				return e
			}
			ptx, e := parseCandidate(pc)
			if e != nil {
				return e
			}
			facts.Inputs = append(facts.Inputs, classification.InputFact{Prev: classification.Outpoint{Genesis: ref.Genesis, TxID: prev.Hash, Vout: prev.Index}, Evidence: pr, AmountSat: output.AmountSat, Script: output.Script, Position: evidence.Position{BlockHash: pr.BlockHash, Height: pc.Height(), TxIndex: pr.TxIndex}, Coinbase: blockchain.IsCoinBaseTx(ptx)})
			deps = append(deps, pr)
		}
		for i := range tx.TxOut {
			op := classification.Outpoint{Genesis: ref.Genesis, TxID: ref.TxID, Vout: uint32(i)}
			spends, e := classification.FindKnownSpend(r, h, types.EvidenceConfig(), op)
			if e != nil {
				return e
			}
			if len(spends) > 0 {
				facts.KnownSpent = append(facts.KnownSpent, op)
			}
			for _, s := range spends {
				deps = append(deps, s.Evidence)
			}
		}
		return nil
	})
	if e != nil {
		return out, facts, nil, e
	}
	reader, e := k.committedRegistry(ctx, h)
	if e != nil {
		return out, facts, nil, e
	}
	// Preserve the old bounded debug snapshot without materializing v2 state.
	if legacy, ok := reader.(classification.SliceReader); ok {
		facts.Registry = legacy.Snapshot
	}
	out, e = classification.ClassifyWithRegistry(tx, facts, reader)
	return out, facts, deps, e
}
func (k Keeper) ApplyEvidenceEffects(ctx sdk.Context, c evidence.Candidate, p types.Params, eventChanges ...*btcEventChanges) error {
	tx, e := parseCandidate(c)
	if e != nil {
		return e
	}
	ip := p.EffectiveIssuanceParams()
	// D13 remains usable for larger inclusion candidates. Unsupported facts cannot
	// become credits; reject them only when the issuance feature is enabled.
	effects, e := classification.BuildEffects(tx, c.Ref(), c.Height(), ip.ClassificationLimits())
	if errors.Is(e, classification.ErrBudget) && !ip.Enabled {
		return nil
	}
	if e != nil {
		return e
	}
	for _, out := range effects.Outputs {
		if e = k.watchBTCDeposit(ctx, changeSet(eventChanges), out.Outpoint); e != nil {
			return e
		}
	}
	return newSDKStore(ctx, k.storeKey, false).Update(func(w kv.Writer) error { return classification.ApplyEffects(w, effects, ip.FactLimits()) })
}
func (q queryServer) DepositClassification(goCtx context.Context, req *types.QueryDepositClassificationRequest) (*types.QueryDepositClassificationResponse, error) {
	if req == nil || req.TxRef == nil || len(req.PrevoutRefs) > 16 {
		return nil, status.Error(codes.InvalidArgument, "exact bounded evidence references required")
	}
	ref, e := req.TxRef.Core()
	if e != nil {
		return nil, status.Error(codes.InvalidArgument, e.Error())
	}
	var prevs []evidence.Ref
	for _, pr := range req.PrevoutRefs {
		r, e := pr.Core()
		if e != nil {
			return nil, status.Error(codes.InvalidArgument, e.Error())
		}
		prevs = append(prevs, r)
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	result, _, _, e := q.ResolveClassificationFacts(ctx, ref, prevs)
	if e != nil {
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	out := &types.QueryDepositClassificationResponse{Kind: string(result.Kind), FeeKnown: result.FeeKnown, FeeSat: uint64(result.FeeSat), RuleVersion: 1, VerificationScope: "PREVIEW_NOT_POSITION_OR_UNSPENT_PROOF"}
	s, e := q.Keeper.Status(ctx)
	if e != nil {
		return nil, e
	}
	tip := protoTip(s.Tip)
	out.Tip = &tip
	for _, d := range result.Outputs {
		o := types.OutputClassification{Vout: d.Outpoint.Vout, AmountSat: uint64(d.AmountSat), Recipient: d.Recipient, Controlled: d.Controlled, EligibleForCreditChecks: d.EligibleForCreditChecks}
		for _, reason := range d.Reasons {
			o.Reasons = append(o.Reasons, string(reason))
		}
		out.Outputs = append(out.Outputs, o)
	}
	return out, nil
}
