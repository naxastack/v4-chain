package redemption

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

const (
	PhaseAwaitingBitcoin = "AwaitingBitcoin"
	PhaseIncluded        = "Included"
	PhaseSettled         = "Settled"
	PhaseRestricted      = "Restricted"
)

// PaymentInclusion is an accepted-chain position. It does not burn or move reserve.
type PaymentInclusion struct {
	Version        uint16
	PermitID, TxID [32]byte
	Ref            evidence.Ref
	Height         uint32
}

// Settlement is permanent. Displaced records an accepted-chain departure without a second burn.
type Settlement struct {
	Version                uint16
	PermitID, PlanID, TxID [32]byte
	WTxID                  [32]byte
	Inclusion              PaymentInclusion
	SettledHeight          uint64
	ChangeOutpoint         classification.Outpoint
	Displaced              bool
}

type SettleRequest struct {
	PermitID [32]byte
	Raw      []byte
	Proof    evidence.Request
	Depth    uint32
	Height   uint64
}

type SettleEffects struct {
	Spend   func(UTXO) error
	Change  func(classification.Outpoint, uint64) error
	Burn    func(uint64) error
	Restore func(classification.Outpoint, uint64) (blocked bool, err error)
}

type SettleResult struct {
	IncludedOnly bool
	Inclusion    PaymentInclusion
	Settlement   Settlement
}

var displacedCountKey = []byte(Prefix + "displaced-count")

// DisplacedCount is a fixed-size host pause guard, not a scan of past payments.
func DisplacedCount(g Getter) (uint64, error) {
	var count uint64
	_, err := load(g, displacedCountKey, &count)
	return count, err
}

func PaymentTxKey(id chainhash.Hash) []byte {
	return []byte(fmt.Sprintf("%spayment-txid/%x", Prefix, id[:]))
}
func InclusionKey(permit [32]byte) []byte {
	return []byte(fmt.Sprintf("%sinclusion/%x", Prefix, permit[:]))
}
func SettlementKey(permit [32]byte) []byte {
	return []byte(fmt.Sprintf("%ssettlement/%x", Prefix, permit[:]))
}
func InclusionBlockPrefix(block chainhash.Hash) []byte {
	return []byte(fmt.Sprintf("%sinclusion-block/%x/", Prefix, block[:]))
}
func InclusionBlockKey(block chainhash.Hash, permit [32]byte) []byte {
	return append(InclusionBlockPrefix(block), []byte(hex.EncodeToString(permit[:]))...)
}
func PermitFromInclusionBlockKey(block chainhash.Hash, key []byte) ([32]byte, error) {
	var id [32]byte
	prefix := InclusionBlockPrefix(block)
	if !bytes.HasPrefix(key, prefix) {
		return id, ErrState
	}
	raw, e := hex.DecodeString(string(key[len(prefix):]))
	if e != nil || len(raw) != 32 || hex.EncodeToString(raw) != string(key[len(prefix):]) {
		return id, ErrState
	}
	copy(id[:], raw)
	return id, nil
}
func UnsignedTxID(raw []byte) (chainhash.Hash, error) {
	var tx wire.MsgTx
	if len(raw) == 0 || len(raw) > 8192 || tx.Deserialize(bytes.NewReader(raw)) != nil || tx.SerializeSize() != len(raw) {
		return chainhash.Hash{}, ErrState
	}
	return tx.TxHash(), nil
}
func PaymentRequest(g Getter, id chainhash.Hash) ([32]byte, bool, error) {
	var request [32]byte
	ok, e := load(g, PaymentTxKey(id), &request)
	if e != nil || !ok {
		return request, ok, e
	}
	if request == ([32]byte{}) {
		return request, false, ErrState
	}
	return request, true, nil
}
func GetInclusion(g Getter, permit [32]byte) (PaymentInclusion, bool, error) {
	var v PaymentInclusion
	ok, e := load(g, InclusionKey(permit), &v)
	if ok && e == nil && (v.Version != 1 || v.PermitID != permit || v.TxID == ([32]byte{})) {
		e = ErrState
	}
	return v, ok, e
}
func GetSettlement(g Getter, permit [32]byte) (Settlement, bool, error) {
	var v Settlement
	ok, e := load(g, SettlementKey(permit), &v)
	if ok && e == nil && (v.Version != 1 || v.PermitID != permit || v.PlanID == ([32]byte{}) || v.TxID == ([32]byte{}) || v.SettledHeight == 0 || v.Inclusion.PermitID != permit || v.Inclusion.TxID != v.TxID) {
		e = ErrState
	}
	return v, ok, e
}
func changeVout(p Plan) (uint32, bool, error) {
	if p.ChangeSat == 0 {
		return 0, false, nil
	}
	var tx wire.MsgTx
	if tx.Deserialize(bytes.NewReader(p.UnsignedTx)) != nil || len(p.Inputs) == 0 {
		return 0, false, ErrState
	}
	script := p.Inputs[0].Script
	for i, out := range tx.TxOut {
		if out.Value == int64(p.ChangeSat) && bytes.Equal(out.PkScript, script) {
			return uint32(i), true, nil
		}
	}
	return 0, false, ErrState
}

// IsReservedChange reports the change output of the plan bound to txid.
// Scanners must not observe that output as a new deposit.
func IsReservedChange(g Getter, txid chainhash.Hash, vout uint32) (bool, error) {
	request, ok, e := PaymentRequest(g, txid)
	if e != nil || !ok {
		return false, e
	}
	r, ok, e := GetRequest(g, request)
	if e != nil {
		return false, e
	}
	if !ok || (r.State != Planned && r.State != AuthorizedState && r.State != Signed) {
		return false, nil
	}
	p, ok, e := GetPlan(g, r.ID, r.Revision)
	if e != nil || !ok {
		if e == nil {
			e = ErrState
		}
		return false, e
	}
	got, e := UnsignedTxID(p.UnsignedTx)
	if e != nil || got != txid {
		if e == nil {
			e = ErrState
		}
		return false, e
	}
	index, found, e := changeVout(p)
	return found && index == vout, e
}

// ReservedPlan returns the plan whose non-witness transaction is txid.
func ReservedPlan(g Getter, txid chainhash.Hash) (Request, Plan, bool, error) {
	var r Request
	var p Plan
	request, ok, e := PaymentRequest(g, txid)
	if e != nil || !ok {
		return r, p, false, e
	}
	r, ok, e = GetRequest(g, request)
	if e != nil || !ok {
		if e == nil {
			e = ErrState
		}
		return r, p, false, e
	}
	if r.State != Planned && r.State != AuthorizedState && r.State != Signed {
		return r, p, false, nil
	}
	p, ok, e = GetPlan(g, r.ID, r.Revision)
	if e != nil || !ok {
		if e == nil {
			e = ErrState
		}
		return r, p, false, e
	}
	got, e := UnsignedTxID(p.UnsignedTx)
	if e != nil || got != txid {
		if e == nil {
			e = ErrState
		}
		return r, p, false, e
	}
	return r, p, true, nil
}

func writeInclusion(w kv.Writer, permit, txid [32]byte, ref evidence.Ref, height uint32) (PaymentInclusion, error) {
	next := PaymentInclusion{Version: 1, PermitID: permit, TxID: txid, Ref: ref, Height: height}
	old, found, e := GetInclusion(w, permit)
	if e != nil {
		return next, e
	}
	if found && old.Ref.BlockHash != ref.BlockHash {
		if e = w.Delete(InclusionBlockKey(old.Ref.BlockHash, permit)); e != nil {
			return next, e
		}
	}
	if e = save(w, InclusionKey(permit), next); e != nil {
		return next, e
	}
	return next, save(w, InclusionBlockKey(ref.BlockHash, permit), permit)
}
func confirmations(tip, block uint32) (uint32, error) {
	if tip < block || tip-block == ^uint32(0) {
		return 0, ErrState
	}
	return tip - block + 1, nil
}

// Settle records inclusion below the current confirmation depth and burns once at that depth.
// The caller supplies the atomic writer. A returned error leaves that writer uncommitted.
func Settle(w kv.Writer, view evidence.AcceptedHeaderView, in SettleRequest, fx SettleEffects) (SettleResult, error) {
	var out SettleResult
	if view == nil || in.Depth == 0 || in.Height == 0 || fx.Spend == nil || fx.Burn == nil {
		return out, ErrInvalid
	}
	permit, ok, e := GetPermitByID(w, in.PermitID)
	if e != nil {
		return out, e
	}
	if !ok {
		return out, ErrInvalid
	}
	contract, _, e := ValidateAuthorizedContract(w, permit.RequestID)
	if e != nil {
		return out, e
	}
	p := contract.Plan
	txid, e := UnsignedTxID(p.UnsignedTx)
	if e != nil {
		return out, e
	}
	var txidBytes [32]byte
	copy(txidBytes[:], txid[:])
	bound, ok, e := PaymentRequest(w, txid)
	if e != nil {
		return out, e
	}
	if !ok || bound != permit.RequestID {
		return out, ErrState
	}
	if contract.Request.State != AuthorizedState && contract.Request.State != Signed {
		return out, ErrState
	}
	verified, e := VerifySignedTransaction(contract, in.Raw)
	if e != nil {
		return out, e
	}
	if verified.TxID != txid {
		return out, ErrConflict
	}
	if signed, found, e := LoadSigned(w, permit.RequestID); e != nil {
		return out, e
	} else if found {
		if signed.TxID != txidBytes {
			return out, ErrConflict
		}
	} else if _, e = SubmitSigned(w, permit.RequestID, in.Raw, in.Height); e != nil {
		return out, e
	}
	if existing, found, e := GetSettlement(w, permit.ID); e != nil {
		return out, e
	} else if found && !existing.Displaced {
		if existing.TxID != txidBytes {
			return out, ErrConflict
		}
		out.Settlement = existing
		return out, nil
	}
	amounts, e := planAmounts(contract.Request, p)
	if e != nil {
		return out, e
	}
	proof := in.Proof
	proof.RawTx = append([]byte(nil), in.Raw...)
	if proof.Genesis == (chainhash.Hash{}) {
		proof.Genesis = contract.Request.Genesis
	}
	if proof.RuleVersion == 0 {
		proof.RuleVersion = 1
	}
	if proof.Genesis != contract.Request.Genesis || proof.RuleVersion != 1 {
		return out, ErrInvalid
	}
	candidate, e := evidence.Verify(proof, view, evidence.Config{Genesis: proof.Genesis, RuleVersion: 1})
	if e != nil {
		return out, e
	}
	if candidate.Ref().TxID != txid {
		return out, ErrConflict
	}
	tip, e := view.AcceptedTip()
	if e != nil {
		return out, e
	}
	if !tip.Ready || !tip.Canonical {
		return out, evidence.ErrNotCurrent
	}
	conf, e := confirmations(tip.Height, candidate.Height())
	if e != nil {
		return out, e
	}
	inclusion, e := writeInclusion(w, permit.ID, txidBytes, candidate.Ref(), candidate.Height())
	if e != nil {
		return out, e
	}
	out.Inclusion = inclusion
	if conf < in.Depth {
		out.IncludedOnly = true
		return out, nil
	}
	if existing, found, e := GetSettlement(w, permit.ID); e != nil {
		return out, e
	} else if found && existing.Displaced {
		return restoreSettlement(w, existing, inclusion, in.Height, amounts.change, fx)
	}
	for _, input := range p.Inputs {
		if e = fx.Spend(input); e != nil {
			return out, e
		}
	}
	var change classification.Outpoint
	if amounts.change > 0 {
		if fx.Change == nil {
			return out, ErrInvalid
		}
		index, found, e := changeVout(p)
		if e != nil || !found {
			if e == nil {
				e = ErrState
			}
			return out, e
		}
		change = classification.Outpoint{Genesis: contract.Request.Genesis, TxID: txid, Vout: index}
		if e = fx.Change(change, amounts.change); e != nil {
			return out, e
		}
	}
	if e = fx.Burn(amounts.gross); e != nil {
		return out, e
	}
	if e = consumeLockedReservation(w, permit.RequestID); e != nil {
		return out, e
	}
	var wtxid [32]byte
	copy(wtxid[:], verified.WTxID[:])
	settlement := Settlement{Version: 1, PermitID: permit.ID, PlanID: p.ID, TxID: txidBytes, WTxID: wtxid, Inclusion: inclusion, SettledHeight: in.Height, ChangeOutpoint: change}
	if e = save(w, SettlementKey(permit.ID), settlement); e != nil {
		return out, e
	}
	if e = SyncPaymentPending(w, permit.RequestID); e != nil {
		return out, e
	}
	out.Settlement = settlement
	return out, nil
}
func restoreSettlement(w kv.Writer, existing Settlement, inclusion PaymentInclusion, height, change uint64, fx SettleEffects) (SettleResult, error) {
	var out SettleResult
	out.Inclusion = inclusion
	if change > 0 {
		if fx.Restore == nil {
			return out, ErrInvalid
		}
		blocked, e := fx.Restore(existing.ChangeOutpoint, change)
		if e != nil {
			return out, e
		}
		if blocked {
			existing.Inclusion = inclusion
			if e = save(w, SettlementKey(existing.PermitID), existing); e != nil {
				return out, e
			}
			out.Settlement = existing
			return out, nil
		}
	}
	existing.Displaced = false
	existing.Inclusion = inclusion
	existing.SettledHeight = height
	if e := save(w, SettlementKey(existing.PermitID), existing); e != nil {
		return out, e
	}
	count, e := DisplacedCount(w)
	if e != nil {
		return out, e
	}
	if count == 0 {
		return out, ErrState
	}
	if e = save(w, displacedCountKey, count-1); e != nil {
		return out, e
	}
	permit, found, e := GetPermitByID(w, existing.PermitID)
	if e != nil {
		return out, e
	}
	if !found {
		return out, ErrState
	}
	if e = SyncPaymentPending(w, permit.RequestID); e != nil {
		return out, e
	}
	out.Settlement = existing
	return out, nil
}

type amounts struct{ input, change, gross uint64 }

func planAmounts(r Request, p Plan) (amounts, error) {
	var a amounts
	for _, u := range p.Inputs {
		if u.AmountSat > MaxMoney-a.input {
			return a, ErrInvalid
		}
		a.input += u.AmountSat
	}
	a.change = p.ChangeSat
	a.gross = r.GrossSat
	if a.input != p.ReceiveSat+p.ChangeSat+p.FeeSat || a.gross != p.ReceiveSat+p.FeeSat || p.ReceiveSat < r.MinReceiveSat || p.FeeSat > r.MaxFeeSat {
		return a, ErrState
	}
	return a, nil
}
func consumeLockedReservation(w kv.Writer, id [32]byte) error {
	r, ok, e := GetRequest(w, id)
	if e != nil {
		return e
	}
	if !ok || r.State != Signed {
		return ErrState
	}
	p, ok, e := GetPlan(w, id, r.Revision)
	if e != nil {
		return e
	}
	if !ok {
		return ErrState
	}
	for _, u := range p.Inputs {
		v, ok, e := GetReservation(w, u.Outpoint)
		if e != nil {
			return e
		}
		if !ok || v != (Reservation{id, p.ID, p.Revision}) {
			return ErrState
		}
	}
	total, e := GetTotals(w)
	if e != nil {
		return e
	}
	var count uint64
	if _, e = load(w, ownerKey(r.Owner), &count); e != nil {
		return e
	}
	if total.Open == 0 || total.LockedSat < r.GrossSat || count == 0 {
		return ErrState
	}
	for _, u := range p.Inputs {
		if e = w.Delete(ReservationKey(u.Outpoint)); e != nil {
			return e
		}
	}
	total.Open--
	total.LockedSat -= r.GrossSat
	count--
	if e = save(w, ownerKey(r.Owner), count); e != nil {
		return e
	}
	return save(w, totalsKey, total)
}

// Displace marks one settled payment whose inclusion block left the accepted chain.
// Unsettled inclusions are ignored. Burn is untouched.
func Displace(w kv.Writer, permit [32]byte, block chainhash.Hash, release func(classification.Outpoint) error) error {
	s, ok, e := GetSettlement(w, permit)
	if e != nil || !ok || s.Displaced || s.Inclusion.Ref.BlockHash != block {
		return e
	}
	if s.ChangeOutpoint.TxID != (chainhash.Hash{}) {
		if release == nil {
			return ErrInvalid
		}
		if e = release(s.ChangeOutpoint); e != nil {
			return e
		}
	}
	s.Displaced = true
	if e = save(w, SettlementKey(permit), s); e != nil {
		return e
	}
	count, e := DisplacedCount(w)
	if e != nil {
		return e
	}
	if count == ^uint64(0) {
		return ErrState
	}
	if e = save(w, displacedCountKey, count+1); e != nil {
		return e
	}
	p, found, e := GetPermitByID(w, permit)
	if e != nil {
		return e
	}
	if !found {
		return ErrState
	}
	return SyncPaymentPending(w, p.RequestID)
}

func validateDisplacedCount(r kv.Reader) error {
	var actual uint64
	if e := r.ForEach([]byte(Prefix+"settlement/"), func(key, _ []byte) error {
		id, e := signingID(key, "settlement")
		if e != nil {
			return e
		}
		settled, ok, e := GetSettlement(r, id)
		if e != nil {
			return e
		}
		if !ok {
			return ErrState
		}
		if settled.Displaced {
			if actual == ^uint64(0) {
				return ErrState
			}
			actual++
		}
		return nil
	}); e != nil {
		return e
	}
	count, e := DisplacedCount(r)
	if e != nil {
		return e
	}
	if count != actual {
		return ErrState
	}
	return nil
}

// Phase hides an inclusion whose block is no longer canonical and never writes.
func Phase(g Getter, permit [32]byte, canonical func(chainhash.Hash) bool, tip, depth uint32) (string, error) {
	if canonical == nil || depth == 0 {
		return "", ErrInvalid
	}
	s, settled, e := GetSettlement(g, permit)
	if e != nil {
		return "", e
	}
	if settled {
		if s.Displaced {
			return PhaseRestricted, nil
		}
		return PhaseSettled, nil
	}
	inclusion, ok, e := GetInclusion(g, permit)
	if e != nil || !ok || !canonical(inclusion.Ref.BlockHash) {
		return PhaseAwaitingBitcoin, e
	}
	conf, e := confirmations(tip, inclusion.Height)
	if e != nil {
		return "", e
	}
	if conf < depth {
		return PhaseIncluded, nil
	}
	return PhaseIncluded, nil
}
func requestSettled(r kv.Reader, id [32]byte) (bool, error) {
	permit, ok, e := LoadPermit(r, id)
	if e != nil || !ok {
		return false, e
	}
	_, ok, e = GetSettlement(r, permit.ID)
	return ok, e
}
func validateSettlementKey(r kv.Reader, key []byte) error {
	switch {
	case bytes.HasPrefix(key, []byte(Prefix+"payment-txid/")):
		raw := strings.TrimPrefix(string(key), Prefix+"payment-txid/")
		b, e := hex.DecodeString(raw)
		if e != nil || len(b) != 32 || hex.EncodeToString(b) != raw {
			return ErrState
		}
		var txid chainhash.Hash
		copy(txid[:], b)
		if _, _, ok, e := ReservedPlan(r, txid); e != nil || !ok {
			if e == nil {
				e = ErrState
			}
			return e
		}
		return nil
	case bytes.HasPrefix(key, []byte(Prefix+"inclusion/")):
		id, e := signingID(key, "inclusion")
		if e != nil {
			return e
		}
		inclusion, ok, e := GetInclusion(r, id)
		if e != nil || !ok || !bytes.Equal(key, InclusionKey(id)) || inclusion.Ref.TxID == (chainhash.Hash{}) {
			if e == nil {
				e = ErrState
			}
			return e
		}
		return nil
	case bytes.HasPrefix(key, []byte(Prefix+"settlement/")):
		id, e := signingID(key, "settlement")
		if e != nil {
			return e
		}
		if _, ok, e := GetSettlement(r, id); e != nil || !ok || !bytes.Equal(key, SettlementKey(id)) {
			if e == nil {
				e = ErrState
			}
			return e
		}
		return nil
	case bytes.HasPrefix(key, []byte(Prefix+"inclusion-block/")):
		rest := strings.TrimPrefix(string(key), Prefix+"inclusion-block/")
		parts := strings.Split(rest, "/")
		if len(parts) != 2 {
			return ErrState
		}
		blockRaw, e := hex.DecodeString(parts[0])
		if e != nil || len(blockRaw) != 32 {
			return ErrState
		}
		var block chainhash.Hash
		copy(block[:], blockRaw)
		permit, e := PermitFromInclusionBlockKey(block, key)
		if e != nil {
			return e
		}
		var stored [32]byte
		ok, e := load(r, key, &stored)
		if e != nil || !ok || stored != permit {
			return ErrState
		}
		inclusion, ok, e := GetInclusion(r, permit)
		if e != nil || !ok || inclusion.Ref.BlockHash != block {
			if e == nil {
				e = ErrState
			}
			return e
		}
		return nil
	default:
		return ErrState
	}
}
