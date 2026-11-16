package redemption

import (
	"bytes"
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"testing"
)

type memory map[string][]byte

func (m memory) Get(k []byte) ([]byte, error) { return bytes.Clone(m[string(k)]), nil }
func (m memory) Put(k, v []byte) error        { m[string(k)] = bytes.Clone(v); return nil }
func (m memory) Delete(k []byte) error        { delete(m, string(k)); return nil }
func atomic(m memory, f func(kv.Writer) error) error {
	n := memory{}
	for k, v := range m {
		n[k] = bytes.Clone(v)
	}
	if e := f(n); e != nil {
		return e
	}
	clear(m)
	for k, v := range n {
		m[k] = v
	}
	return nil
}
func TestReservationAndRefund(t *testing.T) {
	m := memory{}
	r, u := fixture()
	calls := 0
	create := func(r Request) error {
		return atomic(m, func(w kv.Writer) error { _, _, e := CreateLocked(w, r, func() error { calls++; return nil }); return e })
	}
	if e := create(r); e != nil {
		t.Fatal(e)
	}
	if e := create(r); e != nil || calls != 1 {
		t.Fatal("duplicate debit", e)
	}
	r2 := r
	r2.ClientID[0] = 2
	r2.ID = RequestID(r2)
	if e := create(r2); e != nil {
		t.Fatal(e)
	}
	p, e := BuildUnsignedPlan(r, u, 1, 2)
	if e != nil {
		t.Fatal(e)
	}
	if e = atomic(m, func(w kv.Writer) error { return ReservePlan(w, r.ID, p) }); e != nil {
		t.Fatal(e)
	}
	p2, _ := BuildUnsignedPlan(r2, u, 1, 2)
	if atomic(m, func(w kv.Writer) error { return ReservePlan(w, r2.ID, p2) }) == nil {
		t.Fatal("double reservation")
	}
	before := len(m)
	if atomic(m, func(w kv.Writer) error {
		return Cancel(w, r.ID, r.Owner, func() error { return errors.New("bank failure") })
	}) == nil || len(m) != before {
		t.Fatal("refund rollback")
	}
	if e = atomic(m, func(w kv.Writer) error { return Cancel(w, r.ID, r.Owner, func() error { return nil }) }); e != nil {
		t.Fatal(e)
	}
	if e = atomic(m, func(w kv.Writer) error { return ReservePlan(w, r2.ID, p2) }); e != nil {
		t.Fatal(e)
	}
	if e = atomic(m, func(w kv.Writer) error { return Revoke(w, r2.ID, r2.Owner) }); e != nil {
		t.Fatal(e)
	}
	got, _, _ := GetRequest(m, r2.ID)
	if got.State != Locked || got.Revision != 1 {
		t.Fatal("revision")
	}
	m[string(AuthorizationKey(r2.ID))] = []byte{1}
	if atomic(m, func(w kv.Writer) error { return Cancel(w, r2.ID, r2.Owner, func() error { return nil }) }) == nil {
		t.Fatal("authorized refund")
	}
}
