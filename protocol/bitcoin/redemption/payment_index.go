package redemption

import (
	"bytes"
	"encoding/hex"
	"fmt"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

func PaymentPendingPrefix() []byte { return []byte(Prefix + "payment-pending/") }
func PaymentPendingKey(permit [32]byte) []byte {
	return []byte(fmt.Sprintf("%spayment-pending/%x", Prefix, permit))
}
func PermitFromPaymentPendingKey(key []byte) (id [32]byte, err error) {
	prefix := PaymentPendingPrefix()
	if !bytes.HasPrefix(key, prefix) {
		return id, ErrState
	}
	raw := string(key[len(prefix):])
	b, e := hex.DecodeString(raw)
	if e != nil || len(b) != 32 || hex.EncodeToString(b) != raw {
		return id, ErrState
	}
	copy(id[:], b)
	return id, nil
}
func PaymentPendingRequest(g Getter, permit [32]byte) (id [32]byte, ok bool, err error) {
	ok, err = load(g, PaymentPendingKey(permit), &id)
	if err == nil && ok && id == ([32]byte{}) {
		err = ErrState
	}
	return
}

// ReadSignedMetadata validates persisted bindings without executing scripts.
// A network worker must still call VerifySignedTransaction on the owned result.
func ReadSignedMetadata(g Getter, id [32]byte) (s SignedWithdrawal, ok bool, err error) {
	ok, err = load(g, SignedKey(id), &s)
	if err != nil || !ok {
		return
	}
	c, p, e := ValidateAuthorizedContract(g, id)
	if e != nil {
		return s, ok, e
	}
	if c.Request.State != Signed || s.PermitID != p.ID || s.PlanID != p.PlanID || s.AcceptedHeight < p.AuthorizedHeight || len(s.SignedTx) == 0 || len(s.SignedTx) > 8192 || s.TxID == ([32]byte{}) || s.WTxID == ([32]byte{}) {
		return s, ok, ErrState
	}
	return
}
func needsPaymentPending(g Getter, id [32]byte) (permit [32]byte, want bool, err error) {
	s, ok, e := ReadSignedMetadata(g, id)
	if e != nil || !ok {
		return permit, false, e
	}
	settled, found, e := GetSettlement(g, s.PermitID)
	if e != nil {
		return permit, false, e
	}
	if found && (settled.PlanID != s.PlanID || settled.TxID != s.TxID) {
		return permit, false, ErrState
	}
	return s.PermitID, !found || settled.Displaced, nil
}

// SyncPaymentPending is called inside the host's existing atomic writer.
func SyncPaymentPending(w kv.Writer, id [32]byte) error {
	permit, want, e := needsPaymentPending(w, id)
	if e != nil {
		return e
	}
	if permit == ([32]byte{}) {
		return ErrState
	}
	if want {
		return save(w, PaymentPendingKey(permit), id)
	}
	return w.Delete(PaymentPendingKey(permit))
}
func validatePaymentPendingKey(r kv.Reader, key []byte) error {
	permit, e := PermitFromPaymentPendingKey(key)
	if e != nil {
		return e
	}
	id, ok, e := PaymentPendingRequest(r, permit)
	if e != nil {
		return e
	}
	if !ok {
		return ErrState
	}
	wantPermit, want, e := needsPaymentPending(r, id)
	if e != nil {
		return e
	}
	if !want || permit != wantPermit {
		return ErrState
	}
	return nil
}
func validatePaymentPending(r kv.Reader) error {
	// Reverse validation is streaming, with no history-sized map.
	return r.ForEach([]byte(Prefix+"signed/"), func(key, _ []byte) error {
		id, e := signingID(key, "signed")
		if e != nil {
			return e
		}
		permit, want, e := needsPaymentPending(r, id)
		if e != nil {
			return e
		}
		got, found, e := PaymentPendingRequest(r, permit)
		if e != nil {
			return e
		}
		if found != want || (found && got != id) {
			return ErrState
		}
		return nil
	})
}
