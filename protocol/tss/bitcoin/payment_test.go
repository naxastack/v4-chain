package bitcoin

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
)

func paymentFixture(t *testing.T) (PaymentPlan, OutputPlan, []byte) {
	t.Helper()
	out := OutputPlan{Script: append([]byte{0x51, 0x20}, bytes.Repeat([]byte{1}, 32)...)}
	p, err := BuildPayment(FundingUTXO{Outpoint: wire.OutPoint{Hash: chainhash.Hash{1}, Index: 1}, AmountSat: 100000, Script: out.Script}, out.Script, out.Script, 50000, 2000)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := EncodePaymentRequest(p)
	if err != nil {
		t.Fatal(err)
	}
	return p, out, raw
}

func TestPaymentRequestContractAndMutation(t *testing.T) {
	p, out, raw := paymentFixture(t)
	q, h, err := ValidatePaymentRequest(raw, out)
	if err != nil {
		t.Fatal(err)
	}
	want, err := PaymentHash(p)
	if err != nil || h != want {
		t.Fatal("digest mismatch", err)
	}
	if err = VerifyPayment(q, q.Tx); err != nil {
		t.Fatal(err)
	}
	var req PaymentRequest
	if err = json.Unmarshal(raw, &req); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		edit func(*PaymentRequest)
	}{
		{"version", func(r *PaymentRequest) { r.Version++ }},
		{"amount", func(r *PaymentRequest) { r.AmountSat++ }},
		{"fee", func(r *PaymentRequest) { r.FeeSat++ }},
		{"prevout-value", func(r *PaymentRequest) { r.Input.AmountSat++ }},
		{"prevout", func(r *PaymentRequest) { r.Input.Outpoint.Index++ }},
		{"script", func(r *PaymentRequest) { r.Input.Script[2] ^= 1 }},
		{"change", func(r *PaymentRequest) { r.Change[2] ^= 1 }},
		{"recipient", func(r *PaymentRequest) { r.Recipient[2] ^= 1 }},
		{"tx", func(r *PaymentRequest) { r.UnsignedTx[0] ^= 1 }},
		{"huge-count", func(r *PaymentRequest) {
			r.UnsignedTx = []byte{2, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var r PaymentRequest
			json.Unmarshal(raw, &r)
			tc.edit(&r)
			b, _ := json.Marshal(r)
			if _, _, e := ValidatePaymentRequest(b, out); e == nil {
				t.Fatal("mutation accepted")
			}
		})
	}
	for _, bad := range [][]byte{nil, bytes.Repeat([]byte{'x'}, 4097), append(bytes.Clone(raw), ' '), append([]byte(`{"Unknown":1,`), raw[1:]...), append([]byte(`{"Version":1,`), raw[1:]...)} {
		if _, _, err = ValidatePaymentRequest(bad, out); err == nil {
			t.Fatal("noncanonical request accepted")
		}
	}
	wrong := out
	wrong.Script = bytes.Clone(out.Script)
	wrong.Script[2] ^= 1
	if _, _, err = ValidatePaymentRequest(raw, wrong); err == nil {
		t.Fatal("wrong derived output accepted")
	}
	if err = VerifySignedPayment(raw, out, make([]byte, 64)); err == nil {
		t.Fatal("bad signature accepted")
	}
	// The frozen approval must not follow simultaneous caller mutations.
	p.Tx.TxOut[0].Value++
	p.AmountSat++
	p.ChangeSat--
	p.Tx.TxOut[1].Value--
	if VerifyPayment(p, p.Tx) == nil {
		t.Fatal("approval mutation accepted")
	}
}

func FuzzPaymentRequestBounded(f *testing.F) {
	f.Add([]byte(`{}`))
	f.Add([]byte{0xff})
	f.Fuzz(func(t *testing.T, raw []byte) { ValidatePaymentRequest(raw, OutputPlan{}) })
}

func TestSignedPaymentExecutesExactTemplate(t *testing.T) {
	secret := make([]byte, 32)
	secret[31] = 1
	key, _ := btcec.PrivKeyFromBytes(secret)
	var out OutputPlan
	copy(out.Key[:], schnorr.SerializePubKey(key.PubKey()))
	out.Script = append([]byte{0x51, 0x20}, out.Key[:]...)
	p, e := BuildPayment(FundingUTXO{Outpoint: wire.OutPoint{Hash: chainhash.Hash{1}}, AmountSat: 100000, Script: out.Script}, out.Script, out.Script, 50000, 2000)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := EncodePaymentRequest(p)
	if e != nil {
		t.Fatal(e)
	}
	h, e := PaymentHash(p)
	if e != nil {
		t.Fatal(e)
	}
	signature, e := schnorr.Sign(key, h[:])
	if e != nil {
		t.Fatal(e)
	}
	sig := signature.Serialize()
	if e = VerifySignedPayment(raw, out, sig); e != nil {
		t.Fatal(e)
	}
	for _, bad := range [][]byte{nil, append(bytes.Clone(sig), 0), append([]byte{sig[0] ^ 1}, sig[1:]...)} {
		if VerifySignedPayment(raw, out, bad) == nil {
			t.Fatal("invalid witness accepted")
		}
	}
	var r PaymentRequest
	json.Unmarshal(raw, &r)
	r.FeeSat++
	r.UnsignedTx[len(r.UnsignedTx)-5] ^= 1
	bad, _ := json.Marshal(r)
	if VerifySignedPayment(bad, out, sig) == nil {
		t.Fatal("changed transaction accepted")
	}
}
