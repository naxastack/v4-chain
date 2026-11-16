package redemption

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"io"
)

type Getter interface{ Get([]byte) ([]byte, error) }

func RequestKey(id [32]byte) []byte { return []byte(Prefix + "request/" + hex.EncodeToString(id[:])) }
func planKey(id [32]byte, rev uint64) []byte {
	return []byte(fmt.Sprintf("%splan/%x/%020d", Prefix, id, rev))
}
func ReservationKey(op classification.Outpoint) []byte {
	return append([]byte(Prefix+"reservation/"), classification.OutpointKey(op)...)
}
func AuthorizationKey(id [32]byte) []byte { return []byte(fmt.Sprintf("%sauthorized/%x", Prefix, id)) }
func ownerKey(owner string) []byte {
	return []byte(Prefix + "owner-count/" + hex.EncodeToString([]byte(owner)))
}
func OwnerPrefix(owner string) []byte {
	return []byte(Prefix + "owner/" + hex.EncodeToString([]byte(owner)) + "/")
}
func ownerIndex(r Request) []byte {
	return append(OwnerPrefix(r.Owner), []byte(hex.EncodeToString(r.ID[:]))...)
}

var totalsKey = []byte(Prefix + "totals")

type Totals struct{ Open, LockedSat uint64 }
type Reservation struct {
	RequestID, PlanID [32]byte
	Revision          uint64
}

func load(g Getter, k []byte, v any) (bool, error) {
	b, e := g.Get(k)
	if e != nil || b == nil {
		return false, e
	}
	if len(b) > 16384 {
		return false, ErrLimit
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		return false, ErrState
	}
	return true, nil
}
func save(w kv.Writer, k []byte, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if len(b) > 16384 {
		return ErrLimit
	}
	return w.Put(k, b)
}
func GetRequest(g Getter, id [32]byte) (Request, bool, error) {
	var r Request
	ok, e := load(g, RequestKey(id), &r)
	if e == nil && ok && (r.ID != id || r.ID != RequestID(r) || ValidateRequest(r) != nil || (r.State != Locked && r.State != Planned && r.State != Canceled && r.State != AuthorizedState && r.State != Signed)) {
		e = ErrState
	}
	return r, ok, e
}
func GetPlan(g Getter, id [32]byte, rev uint64) (Plan, bool, error) {
	var p Plan
	ok, e := load(g, planKey(id, rev), &p)
	if ok && e == nil && (p.RequestID != id || p.Revision != rev || (p.State != Planned && p.State != Revoked && p.State != AuthorizedState && p.State != Signed)) {
		e = ErrState
	}
	return p, ok, e
}
func GetReservation(g Getter, op classification.Outpoint) (Reservation, bool, error) {
	var v Reservation
	ok, e := load(g, ReservationKey(op), &v)
	return v, ok, e
}
func GetTotals(g Getter) (Totals, error) {
	var v Totals
	_, e := load(g, totalsKey, &v)
	if e == nil && (v.Open > 1024 || v.LockedSat > MaxMoney) {
		e = ErrState
	}
	return v, e
}
func Authorized(g Getter, id [32]byte) (bool, error) {
	b, e := g.Get(AuthorizationKey(id))
	return b != nil, e
}
func CreateLocked(w kv.Writer, r Request, transfer func() error) (Request, bool, error) {
	if ValidateRequest(r) != nil || r.State != Locked || r.Revision != 0 || r.ID != RequestID(r) {
		return Request{}, false, ErrInvalid
	}
	old, found, e := GetRequest(w, r.ID)
	if e != nil {
		return old, false, e
	}
	if found {
		// Height and policy belong to the original contract, not a retry's context.
		oldCmp, newCmp := old, r
		newCmp.CreatedHeight = oldCmp.CreatedHeight
		newCmp.Policy = oldCmp.Policy
		newCmp.PolicyVersion = oldCmp.PolicyVersion
		if !bytes.Equal(requestEncoding(oldCmp), requestEncoding(newCmp)) {
			return old, false, ErrConflict
		}
		return old, true, nil
	}
	total, e := GetTotals(w)
	if e != nil {
		return r, false, e
	}
	var owner uint64
	if _, e = load(w, ownerKey(r.Owner), &owner); e != nil {
		return r, false, e
	}
	if total.Open >= r.Policy.MaxOpen || owner >= r.Policy.PerOwnerOpen || r.GrossSat > MaxMoney-total.LockedSat {
		return r, false, ErrLimit
	}
	if transfer == nil {
		return r, false, ErrInvalid
	}
	if e = transfer(); e != nil {
		return r, false, e
	}
	total.Open++
	total.LockedSat += r.GrossSat
	owner++
	for _, op := range []func() error{func() error { return save(w, RequestKey(r.ID), r) }, func() error { return save(w, totalsKey, total) }, func() error { return save(w, ownerKey(r.Owner), owner) }, func() error { return save(w, ownerIndex(r), r.ID) }} {
		if e = op(); e != nil {
			return r, false, e
		}
	}
	return r, false, nil
}
func ReservePlan(w kv.Writer, id [32]byte, p Plan) error {
	r, ok, e := GetRequest(w, id)
	if e != nil {
		return e
	}
	if !ok {
		return ErrState
	}
	yes, e := Authorized(w, id)
	if e != nil {
		return e
	}
	if yes {
		return ErrConflict
	}
	txid, e := UnsignedTxID(p.UnsignedTx)
	if e != nil {
		return e
	}
	if r.State == Planned {
		old, found, e := GetPlan(w, id, r.Revision)
		if e != nil {
			return e
		}
		if found && old.ID == p.ID && ValidateUnsignedPlan(r, p) == nil {
			bound, ok, e := PaymentRequest(w, txid)
			if e != nil {
				return e
			}
			if !ok || bound != id {
				return ErrState
			}
			return nil
		}
		return ErrConflict
	}
	if r.State != Locked || p.Revision != r.Revision+1 || ValidateUnsignedPlan(r, p) != nil {
		return ErrInvalid
	}
	for _, u := range p.Inputs {
		_, found, e := GetReservation(w, u.Outpoint)
		if e != nil {
			return e
		}
		if found {
			return ErrConflict
		}
	}
	for _, u := range p.Inputs {
		if e = save(w, ReservationKey(u.Outpoint), Reservation{id, p.ID, p.Revision}); e != nil {
			return e
		}
	}
	bound, found, e := PaymentRequest(w, txid)
	if e != nil {
		return e
	}
	if found && bound != id {
		return ErrConflict
	}
	r.State = Planned
	r.Revision = p.Revision
	if e = save(w, planKey(id, p.Revision), p); e != nil {
		return e
	}
	if e = save(w, RequestKey(id), r); e != nil {
		return e
	}
	return save(w, PaymentTxKey(txid), id)
}
func release(w kv.Writer, r Request) error {
	if r.State != Planned {
		return nil
	}
	p, ok, e := GetPlan(w, r.ID, r.Revision)
	if e != nil {
		return e
	}
	if !ok || ValidateUnsignedPlan(r, p) != nil {
		return ErrState
	}
	for _, u := range p.Inputs {
		v, ok, e := GetReservation(w, u.Outpoint)
		if e != nil {
			return e
		}
		if !ok || v != (Reservation{r.ID, p.ID, p.Revision}) {
			return ErrState
		}
	}
	txid, e := UnsignedTxID(p.UnsignedTx)
	if e != nil {
		return e
	}
	bound, ok, e := PaymentRequest(w, txid)
	if e != nil {
		return e
	}
	if !ok || bound != r.ID {
		return ErrState
	}
	for _, u := range p.Inputs {
		if e = w.Delete(ReservationKey(u.Outpoint)); e != nil {
			return e
		}
	}
	if e = w.Delete(PaymentTxKey(txid)); e != nil {
		return e
	}
	p.State = Revoked
	return save(w, planKey(r.ID, r.Revision), p)
}
func mutable(w kv.Writer, id [32]byte, owner string) (Request, error) {
	r, ok, e := GetRequest(w, id)
	if e != nil {
		return r, e
	}
	if !ok || r.Owner != owner || r.State == Canceled {
		return r, ErrInvalid
	}
	yes, e := Authorized(w, id)
	if e != nil {
		return r, e
	}
	if yes {
		return r, ErrConflict
	}
	return r, nil
}
func Revoke(w kv.Writer, id [32]byte, owner string) error {
	r, e := mutable(w, id, owner)
	if e != nil {
		return e
	}
	if r.State != Planned {
		return ErrInvalid
	}
	if e = release(w, r); e != nil {
		return e
	}
	r.State = Locked
	return save(w, RequestKey(id), r)
}
func Cancel(w kv.Writer, id [32]byte, owner string, refund func() error) error {
	r, ok, e := GetRequest(w, id)
	if e != nil {
		return e
	}
	if ok && r.Owner == owner && r.State == Canceled {
		return nil
	}
	r, e = mutable(w, id, owner)
	if e != nil {
		return e
	}
	total, e := GetTotals(w)
	if e != nil {
		return e
	}
	var count uint64
	if _, e = load(w, ownerKey(owner), &count); e != nil {
		return e
	}
	if total.Open == 0 || total.LockedSat < r.GrossSat || count == 0 || refund == nil {
		return ErrState
	}
	if e = release(w, r); e != nil {
		return e
	}
	if e = refund(); e != nil {
		return e
	}
	total.Open--
	total.LockedSat -= r.GrossSat
	count--
	r.State = Canceled
	if e = save(w, RequestKey(id), r); e != nil {
		return e
	}
	if e = save(w, ownerKey(owner), count); e != nil {
		return e
	}
	return save(w, totalsKey, total)
}
