package keeper

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"math"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

type issuanceEntry struct{ Key, Value []byte }
type issuanceImage struct {
	Format  uint32
	Entries []issuanceEntry
}

func validIssuanceKey(k []byte) bool {
	return bytes.HasPrefix(k, []byte(classification.Prefix)) || bytes.HasPrefix(k, []byte(issuance.Prefix))
}
func (k Keeper) exportIssuance(ctx sdk.Context) ([]byte, error) {
	image := issuanceImage{Format: 2}
	size := 0
	e := newSDKStore(ctx, k.storeKey, true).View(func(r kv.Reader) error {
		for _, prefix := range []string{classification.Prefix, issuance.Prefix} {
			if e := r.ForEach([]byte(prefix), func(key, value []byte) error {
				size += len(key) + len(value)
				if size > 32<<20 || len(image.Entries) >= 100000 {
					return types.ErrBudget
				}
				image.Entries = append(image.Entries, issuanceEntry{key, value})
				return nil
			}); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil {
		return nil, e
	}
	if len(image.Entries) == 0 {
		return nil, nil
	}
	return json.Marshal(image)
}
func (k Keeper) initIssuance(ctx sdk.Context, g types.GenesisState) error {
	if len(g.IssuanceSnapshot) == 0 {
		if g.MigrateLegacyFacts {
			return k.rebuildLegacyFacts(ctx, g.Params)
		}
		if g.Params.EffectiveIssuanceParams().Enabled && g.Evidence != nil && len(g.Evidence.Snapshot) > 0 {
			return errors.New("enabling legacy evidence requires an audited D14 fact snapshot")
		}
		return nil
	}
	var image issuanceImage
	d := json.NewDecoder(bytes.NewReader(g.IssuanceSnapshot))
	d.DisallowUnknownFields()
	if d.Decode(&image) != nil || d.Decode(new(any)) != io.EOF || image.Format != 2 || len(image.Entries) > 100000 {
		return types.ErrStateUnavailable
	}
	return newSDKStore(ctx, k.storeKey, false).Update(func(w kv.Writer) error {
		seen := map[string]bool{}
		size := 0
		for _, entry := range image.Entries {
			size += len(entry.Key) + len(entry.Value)
			if !validIssuanceKey(entry.Key) || len(entry.Value) == 0 || seen[string(entry.Key)] || size > 32<<20 {
				return types.ErrStateUnavailable
			}
			seen[string(entry.Key)] = true
			if e := w.Put(entry.Key, entry.Value); e != nil {
				return e
			}
		}
		s, e := issuance.Summary(w)
		if e != nil {
			return e
		}
		if !s.Paused && s.ReserveSat != s.SupplySat+s.UnissuedSat {
			return types.ErrStateUnavailable
		}
		return nil
	})
}

// rebuildLegacyFacts is an explicit, zero-supply genesis migration. It never
// copies a claimed spend flag or mints an asset. All provenance comes from the
// already audited historical evidence snapshot, including orphan audit records.
func (k Keeper) rebuildLegacyFacts(ctx sdk.Context, p types.Params) error {
	h, e := k.evidenceHeaders(ctx)
	if e != nil {
		return e
	}
	r := sdkReader{ctx.KVStore(k.storeKey)}
	w := sdkWriter{r}
	ip := p.EffectiveIssuanceParams()
	if k.bank == nil {
		return types.ErrIssuanceDisabled
	}
	supply, e := k.bank.SupplySat(ctx)
	if e != nil {
		return e
	}
	if supply != 0 {
		return types.ErrStateUnavailable
	}
	e = evidence.ForEachCandidate(r, h, types.EvidenceConfig(), p.EffectiveEvidenceParams().Limits(), func(c evidence.Candidate) error {
		tx, e := parseCandidate(c)
		if e != nil {
			return e
		}
		effects, e := classification.BuildEffects(tx, c.Ref(), c.Height(), ip.ClassificationLimits())
		if e != nil {
			return e
		}
		return classification.ApplyEffects(w, effects, ip.FactLimits())
	})
	if e != nil {
		return e
	}
	return evidence.ForEachCandidate(r, h, types.EvidenceConfig(), p.EffectiveEvidenceParams().Limits(), func(c evidence.Candidate) error {
		current, e := evidence.VerifyInclusionAtView(c.Request(), h, types.EvidenceConfig(), p.EffectiveEvidenceParams().ConfirmationDepth)
		if errors.Is(e, evidence.ErrNotCurrent) {
			return nil
		}
		if e != nil {
			return e
		}
		return k.observeControlledSources(ctx, current)
	})
}

// validateIssuanceSnapshot checks provenance and totals after import. Genesis
// is a trusted snapshot, not permission to invent bank supply without credits.
func (k Keeper) validateIssuanceSnapshot(ctx sdk.Context, p types.Params) error {
	r := sdkReader{ctx.KVStore(k.storeKey)}
	s, e := issuance.Summary(r)
	if e != nil {
		return e
	}
	h, e := k.evidenceHeaders(ctx)
	if e != nil {
		return e
	}
	var factUsage struct{ Records, Bytes uint64 }
	var factRecords, factBytes uint64
	e = r.ForEach([]byte(classification.Prefix), func(key, value []byte) error {
		if bytes.Equal(key, []byte(classification.Prefix+"usage")) {
			if json.Unmarshal(value, &factUsage) != nil {
				return types.ErrStateUnavailable
			}
			return nil
		}
		if !bytes.HasPrefix(key, []byte(classification.Prefix+"output/")) && !bytes.HasPrefix(key, []byte(classification.Prefix+"spend/")) {
			return types.ErrStateUnavailable
		}
		factRecords++
		factBytes += uint64(len(value))
		return nil
	})
	if e != nil {
		return e
	}
	limits := p.EffectiveIssuanceParams().FactLimits()
	if factUsage.Records != factRecords || factUsage.Bytes != factBytes || factRecords > limits.MaxRecords || factBytes > limits.MaxBytes {
		return types.ErrStateUnavailable
	}
	if p.EffectiveIssuanceParams().Enabled {
		if e = evidence.ForEachCandidate(r, h, types.EvidenceConfig(), p.EffectiveEvidenceParams().Limits(), func(c evidence.Candidate) error {
			tx, e := parseCandidate(c)
			if e != nil {
				return e
			}
			effects, e := classification.BuildEffects(tx, c.Ref(), c.Height(), p.EffectiveIssuanceParams().ClassificationLimits())
			if e != nil {
				return e
			}
			for _, expected := range effects.Outputs {
				actual, found, e := classification.LoadOutput(r, expected.Outpoint)
				if e != nil {
					return e
				}
				if !found || actual.AmountSat != expected.AmountSat || !bytes.Equal(actual.Script, expected.Script) {
					return types.ErrStateUnavailable
				}
				seen := false
				for _, pos := range actual.Positions {
					if pos == expected.Positions[0] {
						seen = true
					}
				}
				if !seen {
					return types.ErrStateUnavailable
				}
			}
			for _, expected := range effects.Spends {
				spends, e := classification.LoadSpendRefs(r, expected.Outpoint)
				if e != nil {
					return e
				}
				seen := false
				for _, s := range spends {
					if s == expected {
						seen = true
					}
				}
				if !seen {
					return types.ErrStateUnavailable
				}
			}
			return nil
		}); e != nil {
			return e
		}
	}
	tip, e := h.AcceptedTip()
	if e != nil {
		return e
	}
	var reserve, supply, unissued, restricted int64
	var credits, maxCreditHeight uint64
	blockTotals := map[uint64]int64{}
	windowTotals := map[uint64]int64{}
	windowBlocks := p.EffectiveIssuanceParams().WindowBlocks
	e = r.ForEach([]byte(issuance.Prefix+"source/"), func(key, value []byte) error {
		var source issuance.Source
		if json.Unmarshal(value, &source) != nil {
			return types.ErrStateUnavailable
		}
		expected := append([]byte(issuance.Prefix+"source/"), classification.OutpointKey(source.Outpoint)...)
		if !bytes.Equal(expected, key) {
			return types.ErrStateUnavailable
		}
		change := source.Reason == "change"
		if change {
			id, found, e := redemption.PaymentRequest(r, source.Outpoint.TxID)
			if e != nil {
				return e
			}
			if !found {
				return types.ErrStateUnavailable
			}
			contract, permit, e := redemption.ValidateAuthorizedContract(r, id)
			if e != nil {
				return e
			}
			settled, found, e := redemption.GetSettlement(r, permit.ID)
			if e != nil {
				return e
			}
			if !found || settled.PlanID != contract.Plan.ID || settled.ChangeOutpoint != source.Outpoint || source.Credited || source.Restricted || source.AmountSat != int64(contract.Plan.ChangeSat) || (source.Active && settled.Displaced) {
				return types.ErrStateUnavailable
			}
		}
		out, found, e := classification.LoadOutput(r, source.Outpoint)
		if e != nil {
			return e
		}
		if !found || out.AmountSat != source.AmountSat {
			return types.ErrStateUnavailable
		}
		provenance, current := false, false
		for _, pos := range out.Positions {
			candidate, found, e := evidence.LoadCandidate(r, h, types.EvidenceConfig(), pos.Evidence)
			if e != nil {
				return e
			}
			if !found {
				return types.ErrStateUnavailable
			}
			tx, e := parseCandidate(candidate)
			if e != nil {
				return e
			}
			if int(source.Outpoint.Vout) >= len(tx.TxOut) || tx.TxOut[source.Outpoint.Vout].Value != source.AmountSat || !bytes.Equal(tx.TxOut[source.Outpoint.Vout].PkScript, out.Script) {
				return types.ErrStateUnavailable
			}
			provenance = true
			head, e := h.Lookup(pos.Evidence.BlockHash)
			if e != nil {
				return e
			}
			if head.Canonical && tip.Height >= head.Height && uint64(tip.Height)-uint64(head.Height)+1 >= uint64(p.EffectiveEvidenceParams().ConfirmationDepth) {
				current = true
			}
		}
		if !provenance {
			return types.ErrStateUnavailable
		}
		if source.Active && tip.Ready && !s.Reconciling {
			if !current {
				return types.ErrStateUnavailable
			}
			spends, e := classification.FindKnownSpend(r, h, types.EvidenceConfig(), source.Outpoint)
			if e != nil {
				return e
			}
			if len(spends) > 0 {
				return types.ErrStateUnavailable
			}
		}
		if source.Active {
			if reserve > classification.MaxMoneySat-source.AmountSat {
				return types.ErrStateUnavailable
			}
			reserve += source.AmountSat
			if !source.Credited && !change {
				unissued += source.AmountSat
				if source.Restricted {
					restricted += source.AmountSat
				}
			}
		}
		return nil
	})
	if e != nil {
		return e
	}
	e = r.ForEach([]byte(issuance.Prefix+"credit/"), func(key, value []byte) error {
		var c issuance.CreditRecord
		if json.Unmarshal(value, &c) != nil || c.State != "committed" || !c.MintConsumed || c.Height == 0 || c.JournalID == 0 || c.Plan.Validate(p.EffectiveIssuanceParams().Core()) != nil {
			return types.ErrStateUnavailable
		}
		if !bytes.Equal(key, append([]byte(issuance.Prefix+"credit/"), classification.OutpointKey(c.Plan.Outpoint)...)) {
			return types.ErrStateUnavailable
		}
		src, ok, e := issuance.GetSource(r, c.Plan.Outpoint)
		if e != nil {
			return e
		}
		if !ok || !src.Credited || src.AmountSat != c.Plan.AmountSat || supply > math.MaxInt64-c.Plan.AmountSat {
			return types.ErrStateUnavailable
		}
		var journalID [8]byte
		binary.BigEndian.PutUint64(journalID[:], c.JournalID)
		raw, e := r.Get(append([]byte(issuance.Prefix+"journal/"), journalID[:]...))
		if e != nil {
			return e
		}
		var j issuance.Journal
		if json.Unmarshal(raw, &j) != nil || j.ID != c.JournalID || j.Operation != "credit" || j.Outpoint != c.Plan.Outpoint || j.AmountSat != c.Plan.AmountSat || j.Height != c.Height {
			return types.ErrStateUnavailable
		}
		supply += c.Plan.AmountSat
		credits++
		blockTotals[c.Height] += c.Plan.AmountSat
		windowTotals[(c.Height-1)/windowBlocks] += c.Plan.AmountSat
		if c.Height > maxCreditHeight {
			maxCreditHeight = c.Height
		}
		return nil
	})
	if e != nil {
		return e
	}
	// Credits are immutable gross issuance history; permanent settlements,
	// including displaced ones, subtract G exactly once from current supply.
	var burned int64
	if e = r.ForEach([]byte(redemption.Prefix+"settlement/"), func(key, value []byte) error {
		var settled redemption.Settlement
		if json.Unmarshal(value, &settled) != nil || !bytes.Equal(key, redemption.SettlementKey(settled.PermitID)) {
			return types.ErrStateUnavailable
		}
		if _, found, e := redemption.GetSettlement(r, settled.PermitID); e != nil || !found {
			return types.ErrStateUnavailable
		}
		permit, found, e := redemption.GetPermitByID(r, settled.PermitID)
		if e != nil {
			return e
		}
		if !found {
			return types.ErrStateUnavailable
		}
		contract, _, e := redemption.ValidateAuthorizedContract(r, permit.RequestID)
		if e != nil {
			return e
		}
		signed, found, e := redemption.LoadSigned(r, permit.RequestID)
		if e != nil {
			return e
		}
		if !found || contract.Request.State != redemption.Signed || signed.TxID != settled.TxID || settled.PlanID != contract.Plan.ID || signed.PlanID != settled.PlanID || contract.Request.GrossSat > uint64(math.MaxInt64-burned) {
			return types.ErrStateUnavailable
		}
		burned += int64(contract.Request.GrossSat)
		return nil
	}); e != nil {
		return e
	}
	if burned > supply {
		return types.ErrStateUnavailable
	}
	supply -= burned
	if supply > classification.MaxMoneySat {
		return types.ErrStateUnavailable
	}
	if reserve != s.ReserveSat || unissued != s.UnissuedSat || restricted != s.RestrictedSat || supply != s.SupplySat || credits != s.Credits {
		return types.ErrStateUnavailable
	}
	if credits > 0 {
		raw, e := r.Get([]byte(issuance.Prefix + "counter"))
		if e != nil {
			return e
		}
		var count struct {
			Height, WindowID    uint64
			BlockSat, WindowSat int64
		}
		id := (maxCreditHeight - 1) / windowBlocks
		if json.Unmarshal(raw, &count) != nil || count.Height != maxCreditHeight || count.WindowID != id || count.BlockSat != blockTotals[maxCreditHeight] || count.WindowSat != windowTotals[id] {
			return types.ErrStateUnavailable
		}
	}
	if p.EffectiveIssuanceParams().Enabled {
		if e = k.ValidateAssetBinding(ctx, p.EffectiveIssuanceParams().Core()); e != nil {
			return e
		}
		bank, e := k.bank.SupplySat(ctx)
		if e != nil {
			return e
		}
		if bank != supply {
			return types.ErrStateUnavailable
		}
	}
	return nil
}
