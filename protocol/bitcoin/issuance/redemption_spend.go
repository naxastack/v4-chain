package issuance

import (
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

func recomputeDeficit(s *ReserveSummary) {
	if s.SupplySat+s.UnissuedSat > s.ReserveSat {
		s.DeficitSat = s.SupplySat + s.UnissuedSat - s.ReserveSat
	} else {
		s.DeficitSat = 0
	}
}

// ReconcileSettlementPause is called by the host in the same cache as a
// displacement/restoration. Even zero or already-spent change must pause;
// restoring one payment must not unpause another unresolved displacement.
func ReconcileSettlementPause(w kv.Writer, unresolved uint64) error {
	s, e := Summary(w)
	if e != nil {
		return e
	}
	if unresolved == 0 && (s.Reason != "settlement_displaced" || s.DeficitSat != 0) {
		return nil
	}
	if unresolved > 0 {
		s.Paused = true
		if s.Reason != "known_spent" {
			s.Reason = "settlement_displaced"
		}
	} else if s.Reason == "settlement_displaced" && s.DeficitSat == 0 {
		s.Paused = false
		s.Reason = ""
	}
	return put(w, summaryKey, s)
}
func putSource(w kv.Writer, s *ReserveSummary, source Source, journal string) error {
	if e := appendJournal(w, s, journal, source.Outpoint, source.AmountSat, source.ObservedAt); e != nil {
		return e
	}
	if e := put(w, key("source", source.Outpoint), source); e != nil {
		return e
	}
	return put(w, summaryKey, s)
}

// RegisterControlledChange adds reserve for an internal change output.
// It does not write a credit, mint, or increase unissued supply.
func RegisterControlledChange(w kv.Writer, op classification.Outpoint, amount int64, height uint64) error {
	if op.Genesis != *chaincfg.RegressionNetParams.GenesisHash || op.TxID == (chainhash.Hash{}) || amount <= 0 || amount > classification.MaxMoneySat {
		return ErrConfig
	}
	if _, found, e := GetSource(w, op); e != nil || found {
		if e != nil {
			return e
		}
		return ErrState
	}
	s, e := Summary(w)
	if e != nil {
		return e
	}
	s.ReserveSat, e = checkedAdd(s.ReserveSat, amount)
	if e != nil {
		return e
	}
	recomputeDeficit(&s)
	source := Source{Outpoint: op, AmountSat: amount, Active: true, Reason: "change", ObservedAt: height}
	return putSource(w, &s, source, "change_registered")
}

// ApplyAuthorizedInputSpend removes an active deposit or change source from reserve.
// It does not pause and does not change unissued or supply.
func ApplyAuthorizedInputSpend(w kv.Writer, op classification.Outpoint, amount int64) error {
	source, ok, e := GetSource(w, op)
	if e != nil {
		return e
	}
	if !ok || !source.Active || source.Restricted || source.AmountSat != amount {
		return ErrPermission
	}
	if !source.Credited && source.Reason != "change" {
		return ErrPermission
	}
	s, e := Summary(w)
	if e != nil {
		return e
	}
	if s.ReserveSat < amount {
		return ErrState
	}
	s.ReserveSat -= amount
	source.Active = false
	if source.Reason != "change" {
		source.Reason = "authorized_spend"
	}
	recomputeDeficit(&s)
	return putSource(w, &s, source, "authorized_spend")
}

// ReleaseControlledChange removes change from reserve without touching unissued supply.
// An inactive change is unchanged, so displacement cannot subtract twice.
func ReleaseControlledChange(w kv.Writer, op classification.Outpoint, pause string) error {
	source, ok, e := GetSource(w, op)
	if e != nil {
		return e
	}
	if !ok || source.Reason != "change" {
		return ErrState
	}
	if !source.Active {
		return nil
	}
	if pause != "known_spent" && pause != "settlement_displaced" {
		return ErrConfig
	}
	s, e := Summary(w)
	if e != nil {
		return e
	}
	if s.ReserveSat < source.AmountSat {
		return ErrState
	}
	s.ReserveSat -= source.AmountSat
	source.Active = false
	if s.Reason != "known_spent" {
		s.Paused = true
		s.Reason = pause
	}
	recomputeDeficit(&s)
	return putSource(w, &s, source, pause)
}

// RestoreControlledChange returns displaced change to reserve without minting.
func RestoreControlledChange(w kv.Writer, op classification.Outpoint) error {
	source, ok, e := GetSource(w, op)
	if e != nil || !ok || source.Reason != "change" {
		if e != nil {
			return e
		}
		return ErrState
	}
	if source.Active {
		return nil
	}
	s, e := Summary(w)
	if e != nil {
		return e
	}
	s.ReserveSat, e = checkedAdd(s.ReserveSat, source.AmountSat)
	if e != nil {
		return e
	}
	source.Active = true
	recomputeDeficit(&s)
	if s.Reason == "settlement_displaced" && s.DeficitSat == 0 {
		s.Paused = false
		s.Reason = ""
	}
	return putSource(w, &s, source, "change_restored")
}

// ReduceLockedSupply burns the issued amount of a settled withdrawal.
// Reserve is updated by the input and change calls in the same writer.
func ReduceLockedSupply(w kv.Writer, amount int64, height uint64) error {
	if amount <= 0 || amount > classification.MaxMoneySat {
		return ErrConfig
	}
	s, e := Summary(w)
	if e != nil {
		return e
	}
	if s.SupplySat < amount {
		return ErrState
	}
	s.SupplySat -= amount
	recomputeDeficit(&s)
	if e = appendJournal(w, &s, "withdrawal_settled", classification.Outpoint{}, amount, height); e != nil {
		return e
	}
	return put(w, summaryKey, s)
}
