package redemption

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"strings"
)

// ValidateState cross-checks persisted relations without a full-table map.
func ValidateState(r kv.Reader) error {
	var total Totals
	if e := r.ForEach([]byte(Prefix+"request/"), func(k, v []byte) error {
		var req Request
		if _, e := load(r, k, &req); e != nil {
			return e
		}
		checked, ok, e := GetRequest(r, req.ID)
		if e != nil {
			return e
		}
		if !ok || !bytes.Equal(k, RequestKey(req.ID)) {
			return ErrState
		}
		req = checked
		var index [32]byte
		ok, e = load(r, ownerIndex(req), &index)
		if e != nil {
			return e
		}
		if !ok || index != req.ID {
			return ErrState
		}
		done, e := requestSettled(r, req.ID)
		if e != nil {
			return e
		}
		if req.State != Canceled && !done {
			total.Open++
			if req.GrossSat > MaxMoney-total.LockedSat {
				return ErrState
			}
			total.LockedSat += req.GrossSat
		}
		if req.State == Planned || req.State == AuthorizedState || req.State == Signed {
			p, ok, e := GetPlan(r, req.ID, req.Revision)
			if e != nil {
				return e
			}
			if !ok || ValidateUnsignedPlan(req, p) != nil {
				return ErrState
			}
			txid, e := UnsignedTxID(p.UnsignedTx)
			if e != nil {
				return e
			}
			bound, ok, e := PaymentRequest(r, txid)
			if e != nil {
				return e
			}
			if !ok || bound != req.ID {
				return ErrState
			}
			if !done {
				for _, u := range p.Inputs {
					v, ok, e := GetReservation(r, u.Outpoint)
					if e != nil {
						return e
					}
					if !ok || v != (Reservation{req.ID, p.ID, p.Revision}) {
						return ErrState
					}
				}
			}
		}
		return nil
	}); e != nil {
		return e
	}
	want, e := GetTotals(r)
	if e != nil {
		return e
	}
	if want != total {
		return ErrState
	}
	var ownerSum uint64
	if e = r.ForEach([]byte(Prefix+"owner-count/"), func(k, v []byte) error {
		owner, e := hex.DecodeString(strings.TrimPrefix(string(k), Prefix+"owner-count/"))
		if e != nil || len(owner) == 0 {
			return ErrState
		}
		var n uint64
		if _, e = load(r, k, &n); e != nil {
			return e
		}
		var actual uint64
		if e = r.ForEach(OwnerPrefix(string(owner)), func(k, v []byte) error {
			var id [32]byte
			if _, e := load(r, k, &id); e != nil {
				return e
			}
			req, ok, e := GetRequest(r, id)
			if e != nil {
				return e
			}
			if !ok || req.Owner != string(owner) || !bytes.Equal(k, ownerIndex(req)) {
				return ErrState
			}
			done, e := requestSettled(r, id)
			if e != nil {
				return e
			}
			if req.State != Canceled && !done {
				actual++
			}
			return nil
		}); e != nil {
			return e
		}
		if n != actual || n > 4 {
			return ErrState
		}
		ownerSum += n
		return nil
	}); e != nil {
		return e
	}
	if ownerSum != total.Open {
		return ErrState
	}
	if e = validateSigningState(r); e != nil {
		return e
	}
	if e = validateDisplacedCount(r); e != nil {
		return e
	}
	if e = validatePaymentPending(r); e != nil {
		return e
	}
	return r.ForEach([]byte(Prefix), func(k, v []byte) error {
		switch {
		case bytes.HasPrefix(k, PaymentPendingPrefix()):
			return validatePaymentPendingKey(r, k)
		case bytes.HasPrefix(k, []byte(Prefix+"plan/")):
			var p Plan
			if _, e := load(r, k, &p); e != nil {
				return e
			}
			req, ok, e := GetRequest(r, p.RequestID)
			if e != nil {
				return e
			}
			if !ok || p.Revision == 0 || p.Revision > req.Revision || !bytes.Equal(k, planKey(p.RequestID, p.Revision)) {
				return ErrState
			}
			q := p
			q.State = Planned
			if ValidateUnsignedPlan(req, q) != nil {
				return ErrState
			}
			if p.State == Planned || p.State == AuthorizedState || p.State == Signed {
				if req.State != p.State || req.Revision != p.Revision {
					return ErrState
				}
			} else if p.State != Revoked {
				return ErrState
			}
		case bytes.HasPrefix(k, []byte(Prefix+"reservation/")):
			var v Reservation
			if _, e := load(r, k, &v); e != nil {
				return e
			}
			req, ok, e := GetRequest(r, v.RequestID)
			if e != nil {
				return e
			}
			if !ok || (req.State != Planned && req.State != AuthorizedState && req.State != Signed) || req.Revision != v.Revision {
				return ErrState
			}
			done, e := requestSettled(r, v.RequestID)
			if e != nil {
				return e
			}
			if done {
				return ErrState
			}
			p, ok, e := GetPlan(r, v.RequestID, v.Revision)
			if e != nil {
				return e
			}
			if !ok || p.ID != v.PlanID {
				return ErrState
			}
			found := false
			for _, u := range p.Inputs {
				if bytes.Equal(k, ReservationKey(u.Outpoint)) {
					found = true
				}
			}
			if !found {
				return ErrState
			}
		case bytes.HasPrefix(k, []byte(Prefix+"owner/")):
			var id [32]byte
			if json.Unmarshal(v, &id) != nil {
				return ErrState
			}
			req, ok, e := GetRequest(r, id)
			if e != nil {
				return e
			}
			if !ok || !bytes.Equal(k, ownerIndex(req)) {
				return ErrState
			}
		case bytes.HasPrefix(k, []byte(Prefix+"permit-id/")), bytes.HasPrefix(k, []byte(Prefix+"permit/")), bytes.HasPrefix(k, []byte(Prefix+"authorized/")), bytes.HasPrefix(k, []byte(Prefix+"attempt/")), bytes.HasPrefix(k, []byte(Prefix+"signed/")), bytes.HasPrefix(k, []byte(Prefix+"root-unsigned/")), bytes.HasPrefix(k, []byte(Prefix+"pending-sign/")):
			return validateSigningKey(r, k)
		case bytes.HasPrefix(k, []byte(Prefix+"payment-txid/")), bytes.HasPrefix(k, []byte(Prefix+"inclusion/")), bytes.HasPrefix(k, []byte(Prefix+"inclusion-block/")), bytes.HasPrefix(k, []byte(Prefix+"settlement/")):
			return validateSettlementKey(r, k)
		case bytes.Equal(k, totalsKey), bytes.Equal(k, displacedCountKey), bytes.HasPrefix(k, []byte(Prefix+"owner-count/")), bytes.HasPrefix(k, []byte(Prefix+"request/")):
		default:
			return ErrState
		}
		return nil
	})
}
