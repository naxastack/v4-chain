package keeper

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"strconv"

	errorsmod "cosmossdk.io/errors"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/headers"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var lastHeaderSubmissionHeight = []byte("btc/host/v1/header-submission-height")
var lastEvidenceSubmissionHeight = []byte("btc/host/v1/evidence-submission-height")

// These host markers enforce the first-version header/evidence block ordering.
// They are deterministic SDK state, never local P2P readiness or a sync vote.
func btcExecutionHeight(ctx sdk.Context) (uint64, error) {
	h := ctx.BlockHeight()
	if h < 0 {
		return 0, types.ErrStateUnavailable
	}
	if ctx.ExecMode() == sdk.ExecModeSimulate || ctx.IsCheckTx() {
		// BaseApp simulation runs over height H's committed state for a future
		// H+1 delivery. Keep within-transaction markers on that same future height.
		// The pinned SDK uses checkState for simulation but does not set
		// ExecModeSimulate. Ordinary CheckTx does not execute message handlers.
		if h == math.MaxInt64 {
			return 0, types.ErrStateUnavailable
		}
		h++
	}
	return uint64(h), nil
}
func (k Keeper) checkOtherBTCPhase(ctx sdk.Context, key []byte) error {
	height, e := btcExecutionHeight(ctx)
	if e != nil {
		return e
	}
	b := ctx.KVStore(k.storeKey).Get(key)
	if b == nil {
		return nil
	}
	if len(b) != 8 {
		return types.ErrStateUnavailable
	}
	if binary.BigEndian.Uint64(b) == height {
		return types.ErrMixedBTCBlock
	}
	return nil
}
func (k Keeper) markBTCPhase(ctx sdk.Context, key []byte) error {
	height, e := btcExecutionHeight(ctx)
	if e != nil {
		return e
	}
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], height)
	ctx.KVStore(k.storeKey).Set(key, b[:])
	return nil
}

type evidenceHeaderView struct{ chain *headers.Chain }

func (v evidenceHeaderView) Lookup(hash chainhash.Hash) (evidence.HeaderView, error) {
	info, e := v.chain.Header(hash)
	if e != nil {
		return evidence.HeaderView{}, e
	}
	var header wire.BlockHeader
	r := bytes.NewReader(info.Raw)
	if e = header.Deserialize(r); e != nil || r.Len() != 0 {
		return evidence.HeaderView{}, evidence.ErrState
	}
	return evidence.HeaderView{Hash: info.Hash, Parent: header.PrevBlock, MerkleRoot: header.MerkleRoot, Height: uint32(info.Height), Canonical: info.Canonical, Ready: v.chain.Ready()}, nil
}
func (v evidenceHeaderView) AcceptedTip() (evidence.HeaderView, error) {
	return v.Lookup(v.chain.Tip().Hash)
}
func (k Keeper) evidenceHeaders(ctx sdk.Context) (evidenceHeaderView, error) {
	c, e := k.chain(ctx, true)
	return evidenceHeaderView{c}, e
}

func mapEvidenceError(e error) error {
	switch {
	case errors.Is(e, evidence.ErrProof), errors.Is(e, evidence.ErrConflict):
		return errorsmod.Wrap(types.ErrInvalidEvidence, e.Error())
	case errors.Is(e, evidence.ErrNotCurrent), errors.Is(e, headers.ErrUnknownParent):
		return errorsmod.Wrap(types.ErrEvidenceNotConfirmed, e.Error())
	case errors.Is(e, evidence.ErrBudget):
		return types.ErrBudget
	case errors.Is(e, evidence.ErrMigrationRequired):
		return types.ErrEvidenceMigration
	default:
		return errorsmod.Wrap(types.ErrStateUnavailable, e.Error())
	}
}

func evidenceProtoView(c evidence.Candidate, v evidenceHeaderView, p types.Params) (types.TxEvidenceView, error) {
	ref := c.Ref()
	head, e := v.Lookup(ref.BlockHash)
	if e != nil {
		return types.TxEvidenceView{}, e
	}
	tip, e := v.AcceptedTip()
	if e != nil {
		return types.TxEvidenceView{}, e
	}
	out := types.TxEvidenceView{Ref: types.EvidenceRefFromCore(ref), RawTx: c.RawTx(), InclusionHeight: c.Height(), Canonical: head.Canonical,
		HeaderReady: p.Enabled && head.Ready && tip.Ready, PositionBinding: "UNBOUND_INCLUSION_CANDIDATE", VerificationScope: "TXID_MERKLE_INCLUSION_ONLY", IssuanceReady: false}
	if out.HeaderReady && out.Canonical && tip.Height >= head.Height {
		out.Confirmations = uint64(tip.Height) - uint64(head.Height) + 1
	}
	out.Confirmed = out.Confirmations >= uint64(p.EffectiveEvidenceParams().ConfirmationDepth)
	proof := c.Request()
	for _, s := range proof.Siblings {
		out.MerkleSiblings = append(out.MerkleSiblings, bytes.Clone(s[:]))
	}
	return out, nil
}

// SubmitTxEvidence persists only a public inclusion candidate. It never reads
// local scanner state or touches bank balances, registry ownership or supply.
func (m msgServer) SubmitTxEvidence(goCtx context.Context, msg *types.MsgSubmitTxEvidence) (*types.MsgSubmitTxEvidenceResponse, error) {
	if msg == nil {
		return nil, types.ErrInvalidEvidence
	}
	if e := msg.ValidateBasic(); e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	if e := m.CheckCommittedAdmission(ctx); e != nil {
		return nil, e
	}
	p, e := m.ModuleParams(ctx)
	if e != nil {
		return nil, mapEvidenceError(e)
	}
	ep := p.EffectiveEvidenceParams()
	if !p.Enabled || !ep.Enabled {
		return nil, types.ErrEvidenceDisabled
	}
	if e = m.checkOtherBTCPhase(ctx, lastHeaderSubmissionHeight); e != nil {
		return nil, e
	}
	req, e := msg.Core()
	if e != nil {
		return nil, e
	}
	ctx.GasMeter().ConsumeGas(25000+uint64(len(req.RawTx))*10+uint64(len(req.Siblings))*1000, "Bitcoin inclusion validation")
	cache, commit := ctx.CacheContext()
	changes, eventErr := m.newBTCEventChanges(cache, false)
	if eventErr != nil {
		return nil, eventErr
	}

	h, e := m.evidenceHeaders(cache)
	if e != nil {
		return nil, mapEvidenceError(e)
	}
	candidate, e := evidence.VerifyInclusionAtView(req, h, types.EvidenceConfig(), ep.ConfirmationDepth)
	if e != nil {
		return nil, mapEvidenceError(e)
	}
	var result evidence.StoreResult
	var stored evidence.Candidate
	e = newSDKStore(cache, m.storeKey, false).Update(func(w kv.Writer) error {
		var e error
		result, e = evidence.StoreCandidate(w, candidate, ep.Limits())
		if e != nil {
			return e
		}
		var found bool
		stored, found, e = evidence.LoadCandidate(w, h, types.EvidenceConfig(), result.Ref)
		if e != nil {
			return e
		}
		if !found {
			return evidence.ErrState
		}
		return nil
	})
	if e != nil {
		return nil, mapEvidenceError(e)
	}
	view, e := evidenceProtoView(stored, h, p)
	if e != nil {
		return nil, mapEvidenceError(e)
	}
	if p.EffectiveIssuanceParams().Enabled {
		if e = m.ApplyEvidenceEffects(cache, stored, p, changes); e != nil {
			return nil, e
		}
		if e = m.applyKnownSourceSpends(cache, stored, changes); e != nil {
			return nil, e
		}
		if e = m.observeControlledSources(cache, stored, changes); e != nil {
			return nil, e
		}
	}
	if e := m.markBTCPhase(cache, lastEvidenceSubmissionHeight); e != nil {
		return nil, e
	}
	if !result.Duplicate {
		ref := candidate.Ref()
		cache.EventManager().EmitEvent(sdk.NewEvent("btc_tx_evidence_stored", sdk.NewAttribute("block_hash", ref.BlockHash.String()), sdk.NewAttribute("txid", ref.TxID.String()), sdk.NewAttribute("tx_index", strconv.FormatUint(uint64(ref.TxIndex), 10)), sdk.NewAttribute("issuance_ready", "false")))
	}
	if eventErr = m.flushBTCEvents(cache, changes); eventErr != nil {
		return nil, eventErr
	}
	commit()
	return &types.MsgSubmitTxEvidenceResponse{Evidence: view, Duplicate: result.Duplicate}, nil
}

func (q queryServer) TxEvidence(goCtx context.Context, req *types.QueryTxEvidenceRequest) (*types.QueryTxEvidenceResponse, error) {
	if req == nil || req.Ref == nil || req.Network != "regtest" {
		return nil, status.Error(codes.InvalidArgument, "exact regtest evidence reference required")
	}
	ref, e := req.Ref.Core()
	if e != nil {
		return nil, status.Error(codes.InvalidArgument, e.Error())
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	p, e := q.ModuleParams(ctx)
	if e != nil {
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	h, e := q.evidenceHeaders(ctx)
	if e != nil {
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	var c evidence.Candidate
	var found bool
	e = newSDKStore(ctx, q.storeKey, true).View(func(r kv.Reader) error {
		var e error
		c, found, e = evidence.LoadCandidate(r, h, types.EvidenceConfig(), ref)
		return e
	})
	if e != nil {
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	if !found {
		return nil, status.Error(codes.NotFound, "Bitcoin inclusion candidate not stored")
	}
	out, e := evidenceProtoView(c, h, p)
	if e != nil {
		return nil, status.Error(codes.FailedPrecondition, e.Error())
	}
	return &types.QueryTxEvidenceResponse{Evidence: out}, nil
}

func (k Keeper) initEvidence(ctx sdk.Context, g *types.EvidenceGenesis, p types.Params) error {
	if g == nil || len(g.Snapshot) == 0 {
		return nil
	}
	h, e := k.evidenceHeaders(ctx)
	if e != nil {
		return e
	}
	return newSDKStore(ctx, k.storeKey, false).Update(func(w kv.Writer) error {
		if g.MigrateLegacy {
			return evidence.MigrateLegacySnapshot(w, g.Snapshot, h, types.EvidenceConfig(), p.EffectiveEvidenceParams().Limits())
		}
		return evidence.Import(w, g.Snapshot, h, types.EvidenceConfig(), p.EffectiveEvidenceParams().Limits())
	})
}
func (k Keeper) exportEvidence(ctx sdk.Context, p types.Params) (*types.EvidenceGenesis, error) {
	h, e := k.evidenceHeaders(ctx)
	if e != nil {
		return nil, e
	}
	var raw []byte
	e = newSDKStore(ctx, k.storeKey, true).View(func(r kv.Reader) error {
		var e error
		raw, e = evidence.Export(r, h, types.EvidenceConfig(), p.EffectiveEvidenceParams().Limits())
		return e
	})
	return &types.EvidenceGenesis{Snapshot: raw}, e
}
