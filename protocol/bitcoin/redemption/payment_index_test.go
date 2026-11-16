package redemption

import (
	"bytes"
	"errors"
	"reflect"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

func assertPaymentIndex(t *testing.T, m memory, permit, id [32]byte, want bool) {
	t.Helper()
	got, ok, e := PaymentPendingRequest(m, permit)
	if e != nil || ok != want || (ok && got != id) {
		t.Fatalf("pending %t %x %v, want %t", ok, got, e, want)
	}
	if e = ValidateState(m); e != nil {
		t.Fatal("state audit", e)
	}
}
func TestPaymentPendingLifecycle(t *testing.T) {
	m, r, _, raw, other, _ := funded(t, 15000)
	permit, _, _ := LoadPermit(m, r.ID)
	assertPaymentIndex(t, m, permit.ID, r.ID, false)
	submit := func(raw []byte) error {
		return atomic(m, func(w kv.Writer) error { _, e := SubmitSigned(w, r.ID, raw, 4); return e })
	}
	if e := submit(raw); e != nil {
		t.Fatal(e)
	}
	assertPaymentIndex(t, m, permit.ID, r.ID, true)
	if e := submit(other); e != nil {
		t.Fatal(e)
	}
	saved, _, _ := LoadSigned(m, r.ID)
	if !bytes.Equal(saved.SignedTx, raw) {
		t.Fatal("duplicate changed saved witness")
	}
	view, proof := chainAt(raw, 10, 10)
	settle := func() error {
		return atomic(m, func(w kv.Writer) error {
			_, e := Settle(w, view, SettleRequest{PermitID: permit.ID, Raw: raw, Proof: proof, Depth: 2, Height: 5}, effects(w))
			return e
		})
	}
	if e := settle(); e != nil {
		t.Fatal(e)
	}
	assertPaymentIndex(t, m, permit.ID, r.ID, true)
	view, _ = chainAt(raw, 10, 11)
	if e := settle(); e != nil {
		t.Fatal(e)
	}
	assertPaymentIndex(t, m, permit.ID, r.ID, false)
	if e := settle(); e != nil {
		t.Fatal(e)
	}
	assertPaymentIndex(t, m, permit.ID, r.ID, false)
	if e := atomic(m, func(w kv.Writer) error {
		return Displace(w, permit.ID, proof.BlockHash, func(op classification.Outpoint) error {
			return issuance.ReleaseControlledChange(w, op, "settlement_displaced")
		})
	}); e != nil {
		t.Fatal(e)
	}
	assertPaymentIndex(t, m, permit.ID, r.ID, true)
	if e := settle(); e != nil {
		t.Fatal(e)
	}
	assertPaymentIndex(t, m, permit.ID, r.ID, false)
}

type paymentIndexFault struct {
	kv.Writer
	hit *bool
}

func (w paymentIndexFault) Put(k, v []byte) error {
	if bytes.HasPrefix(k, PaymentPendingPrefix()) {
		*w.hit = true
		return errors.New("payment index put fault")
	}
	return w.Writer.Put(k, v)
}
func (w paymentIndexFault) Delete(k []byte) error {
	if bytes.HasPrefix(k, PaymentPendingPrefix()) {
		*w.hit = true
		return errors.New("payment index delete fault")
	}
	return w.Writer.Delete(k)
}
func TestPaymentPendingAtomicFailures(t *testing.T) {
	for _, stage := range []string{"signed", "settled", "displaced", "restored"} {
		t.Run(stage, func(t *testing.T) {
			m, r, _, raw, _, _ := funded(t, 15000)
			permit, _, _ := LoadPermit(m, r.ID)
			view, proof := chainAt(raw, 10, 11)
			settle := func(w kv.Writer) error {
				_, e := Settle(w, view, SettleRequest{PermitID: permit.ID, Raw: raw, Proof: proof, Depth: 2, Height: 5}, effects(w))
				return e
			}
			displace := func(w kv.Writer) error {
				return Displace(w, permit.ID, proof.BlockHash, func(op classification.Outpoint) error {
					return issuance.ReleaseControlledChange(w, op, "settlement_displaced")
				})
			}
			if stage != "signed" {
				if e := atomic(m, func(w kv.Writer) error { _, e := SubmitSigned(w, r.ID, raw, 4); return e }); e != nil {
					t.Fatal(e)
				}
			}
			if stage == "displaced" || stage == "restored" {
				if e := atomic(m, settle); e != nil {
					t.Fatal(e)
				}
			}
			if stage == "restored" {
				if e := atomic(m, displace); e != nil {
					t.Fatal(e)
				}
			}
			before := memory{}
			for k, v := range m {
				before[k] = bytes.Clone(v)
			}
			hit := false
			apply := func(w kv.Writer) error {
				switch stage {
				case "signed":
					_, e := SubmitSigned(w, r.ID, raw, 4)
					return e
				case "displaced":
					return displace(w)
				default:
					return settle(w)
				}
			}
			e := atomic(m, func(w kv.Writer) error { return apply(paymentIndexFault{w, &hit}) })
			if e == nil || !hit || !reflect.DeepEqual(m, before) {
				t.Fatalf("not atomic hit=%t err=%v", hit, e)
			}
			if e = atomic(m, apply); e != nil {
				t.Fatal(e)
			}
			if e = ValidateState(m); e != nil {
				t.Fatal(e)
			}
		})
	}
}
func TestPaymentPendingAuditRejectsMissingAndOrphan(t *testing.T) {
	m, r, _, raw, _, _ := funded(t, 15000)
	p, _, _ := LoadPermit(m, r.ID)
	if e := atomic(m, func(w kv.Writer) error { _, e := SubmitSigned(w, r.ID, raw, 4); return e }); e != nil {
		t.Fatal(e)
	}
	key := PaymentPendingKey(p.ID)
	saved := bytes.Clone(m[string(key)])
	delete(m, string(key))
	if e := ValidateState(m); e == nil {
		t.Fatal("missing index accepted")
	}
	m[string(key)] = saved
	bad := [32]byte{99}
	m[string(PaymentPendingKey(bad))] = saved
	if e := ValidateState(m); e == nil {
		t.Fatal("orphan index accepted")
	}
}
