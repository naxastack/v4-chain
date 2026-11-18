package keeper

import (
	"context"
	"strconv"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	assettypes "github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

type AssetReader interface {
	GetAsset(sdk.Context, uint32) (assettypes.Asset, bool)
	GetAssetPolicy(sdk.Context, uint32) (assettypes.AssetPolicy, bool)
}
type IssuerBank interface {
	ValidateBinding(sdk.Context, issuance.AssetBinding) error
	MintForCredit(sdk.Context, issuance.Plan) error
	SendCredit(sdk.Context, issuance.Plan) error
	SupplySat(sdk.Context) (int64, error)
}

func (k Keeper) ValidateAssetBinding(ctx sdk.Context, cfg issuance.Config) error {
	if k.assets == nil || k.bank == nil {
		return types.ErrIssuanceDisabled
	}
	a, ok := k.assets.GetAsset(ctx, cfg.Binding.AssetID)
	if !ok {
		return types.ErrCreditUnavailable
	}
	b := cfg.Binding
	if a.Id != b.AssetID || a.Denom != b.Denom || a.Symbol != b.Symbol || a.DenomExponent != b.DenomExponent || a.AtomicResolution != b.AtomicResolution || a.HasMarket {
		return types.ErrCreditUnavailable
	}
	policy, ok := k.assets.GetAssetPolicy(ctx, b.AssetID)
	if !ok || policy.PerpetualEnabled {
		return types.ErrCreditUnavailable
	}
	return k.bank.ValidateBinding(ctx, b)
}
func (m msgServer) CreditDeposit(goCtx context.Context, msg *types.MsgCreditDeposit) (*types.MsgCreditDepositResponse, error) {
	if msg == nil {
		return nil, types.ErrInvalidCredit
	}
	if e := msg.ValidateBasic(); e != nil {
		return nil, e
	}
	ctx := sdk.UnwrapSDKContext(goCtx)
	ref, prevs, e := msg.CoreRefs()
	if e != nil {
		return nil, e
	}
	op := classification.Outpoint{Genesis: ref.Genesis, TxID: ref.TxID, Vout: msg.Vout}
	var record issuance.CreditRecord
	var found bool
	e = newSDKStore(ctx, m.storeKey, true).View(func(r kv.Reader) error { var e error; record, found, e = issuance.GetCredit(r, op); return e })
	if e != nil {
		return nil, e
	}
	if found {
		if record.State != "committed" {
			return nil, types.ErrStateUnavailable
		}
		return &types.MsgCreditDepositResponse{Credit: creditView(record), AlreadyCredited: true}, nil
	}
	if e = m.CheckCommittedAdmission(ctx); e != nil {
		return nil, e
	}
	if e = m.checkOtherBTCPhase(ctx, lastHeaderSubmissionHeight); e != nil {
		return nil, e
	}
	params, e := m.ModuleParams(ctx)
	if e != nil {
		return nil, e
	}
	cfg := params.EffectiveIssuanceParams().Core()
	if !cfg.Enabled {
		return nil, types.ErrIssuanceDisabled
	}
	if e = m.ValidateAssetBinding(ctx, cfg); e != nil {
		return nil, e
	}
	ctx.GasMeter().ConsumeGas(30000+uint64(len(prevs))*15000, "Bitcoin deposit classification and credit")
	cache, commit := ctx.CacheContext()
	changes, eventErr := m.newBTCEventChanges(cache, false)
	if eventErr != nil {
		return nil, eventErr
	}
	if eventErr = m.watchBTCDeposit(cache, changes, op); eventErr != nil {
		return nil, eventErr
	}

	result, _, _, e := m.ResolveClassificationFacts(cache, ref, prevs)
	if e != nil {
		return nil, e
	}
	if int(msg.Vout) >= len(result.Outputs) {
		return nil, types.ErrInvalidCredit
	}
	d := result.Outputs[msg.Vout]
	if !d.EligibleForCreditChecks {
		return nil, types.ErrCreditUnavailable
	}
	if _, e = sdk.AccAddressFromBech32(d.Recipient); e != nil {
		return nil, types.ErrRegistryState
	}
	plan := issuance.Plan{Outpoint: op, Recipient: d.Recipient, AmountSat: d.AmountSat, Ref: ref, RuleVersion: msg.RuleVersion}
	before, e := m.bank.SupplySat(cache)
	if e != nil {
		return nil, e
	}
	current, e := issuance.Summary(sdkReader{cache.KVStore(m.storeKey)})
	if e != nil {
		return nil, e
	}
	if current.SupplySat != before {
		return nil, types.ErrStateUnavailable
	}
	executionHeight, e := btcExecutionHeight(cache)
	if e != nil {
		return nil, e
	}
	writer := sdkWriter{sdkReader{cache.KVStore(m.storeKey)}}
	record, e = issuance.Credit(writer, cfg, plan, int64(executionHeight), func(w kv.Writer, p issuance.Plan) error {
		if e := m.bank.MintForCredit(cache, p); e != nil {
			return e
		}
		return m.bank.SendCredit(cache, p)
	})
	if e != nil {
		return nil, e
	}
	after, e := m.bank.SupplySat(cache)
	if e != nil {
		return nil, e
	}
	if !record.AlreadyCredited && (after < before || after-before != plan.AmountSat) {
		return nil, types.ErrStateUnavailable
	}
	if e = m.markBTCPhase(cache, lastEvidenceSubmissionHeight); e != nil {
		return nil, e
	}
	if !record.AlreadyCredited {
		cache.EventManager().EmitEvent(sdk.NewEvent("btc_deposit_credited", sdk.NewAttribute("txid", op.TxID.String()), sdk.NewAttribute("vout", strconv.FormatUint(uint64(op.Vout), 10)), sdk.NewAttribute("recipient", record.Plan.Recipient), sdk.NewAttribute("amount_sat", strconv.FormatInt(record.Plan.AmountSat, 10))))
	}
	if eventErr = m.flushBTCEvents(cache, changes); eventErr != nil {
		return nil, eventErr
	}
	commit()
	return &types.MsgCreditDepositResponse{Credit: creditView(record), AlreadyCredited: record.AlreadyCredited}, nil
}
func creditView(c issuance.CreditRecord) *types.CreditView {
	ref := types.EvidenceRefFromCore(c.Plan.Ref)
	p := c.Plan.Outpoint
	return &types.CreditView{BitcoinGenesis: append([]byte(nil), p.Genesis[:]...), Txid: append([]byte(nil), p.TxID[:]...), Vout: p.Vout, Recipient: c.Plan.Recipient, AmountSat: uint64(c.Plan.AmountSat), Height: c.Height, JournalId: c.JournalID, FirstEvidence: &ref}
}
func (k Keeper) applyKnownSourceSpends(ctx sdk.Context, c evidence.Candidate, eventChanges ...*btcEventChanges) error {
	tx, e := parseCandidate(c)
	if e != nil {
		return e
	}
	return newSDKStore(ctx, k.storeKey, false).Update(func(w kv.Writer) error {
		authorized, e := reservedPaymentSpend(w, tx, c.Ref().Genesis)
		if e != nil {
			return e
		}
		if authorized {
			return nil
		}
		for _, in := range tx.TxIn {
			op := classification.Outpoint{Genesis: c.Ref().Genesis, TxID: in.PreviousOutPoint.Hash, Vout: in.PreviousOutPoint.Index}
			if e := k.watchBTCDeposit(ctx, changeSet(eventChanges), op); e != nil {
				return e
			}
			source, known, e := issuance.GetSource(w, op)
			if e != nil {
				return e
			}
			if known && source.Reason == "change" {
				if e = issuance.ReleaseControlledChange(w, op, "known_spent"); e != nil {
					return e
				}
				continue
			}
			if known {
				if e = issuance.PauseForUnauthorizedSpend(w); e != nil {
					return e
				}
				// Keep the terminal settled-input classification. The conflicting
				// transaction remains independently indexed as a spend fact.
				if source.Reason == "authorized_spend" {
					continue
				}
			}
			if e := issuance.InvalidateSource(w, op, "known_spent"); e != nil {
				return e
			}
		}
		return nil
	})
}
