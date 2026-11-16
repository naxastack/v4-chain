package bitcoin

import (
	"bytes"
	"encoding/json"
	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"testing"
)

func TestPaymentV2RejectsUntrustedShape(t *testing.T) {
	for _, raw := range [][]byte{nil, []byte(`{}`), []byte(`{"Version":2}`), []byte(`{"Version":2,"extra":true}`), make([]byte, 65537)} {
		if _, _, e := ValidatePaymentV2(raw, OutputPlan{}); e == nil {
			t.Fatal("invalid public contract accepted")
		}
	}
	_, out, legacy := paymentFixture(t)
	if _, _, e := ValidatePaymentV2(legacy, out); e == nil {
		t.Fatal("legacy accepted by node v2 path")
	}
}

type paymentMemory map[string][]byte

func (m paymentMemory) Get(k []byte) ([]byte, error) { return bytes.Clone(m[string(k)]), nil }
func (m paymentMemory) Put(k, v []byte) error        { m[string(k)] = bytes.Clone(v); return nil }
func (m paymentMemory) Delete(k []byte) error        { delete(m, string(k)); return nil }
func paymentV2Fixture(t *testing.T) (PaymentV2, []OutputPlan) {
	t.Helper()
	priv, _ := btcec.PrivKeyFromBytes(bytes.Repeat([]byte{7}, 32))
	root := PublicRoot{}
	copy(root.Point[:], priv.PubKey().SerializeCompressed())
	copy(root.ChainCode[:], bytes.Repeat([]byte{8}, 32))
	outputs := []OutputPlan{}
	inputs := []redemption.UTXO{}
	for i := 0; i < 2; i++ {
		path := []uint32{0, uint32(i + 1)}
		d, e := DerivePath(root, path)
		if e != nil {
			t.Fatal(e)
		}
		out, e := BuildOutput(d)
		if e != nil {
			t.Fatal(e)
		}
		outputs = append(outputs, out)
		u := redemption.UTXO{AmountSat: 9000, Script: out.Script, Path: path, Epoch: 1}
		u.RootID[0] = 2
		u.WalletID[0] = 3
		u.CommitteeHash[0] = 4
		u.Outpoint.Genesis = *chaincfg.RegressionNetParams.GenesisHash
		u.Outpoint.TxID[0] = byte(i + 1)
		u.Ref.Genesis = u.Outpoint.Genesis
		u.Ref.TxID = u.Outpoint.TxID
		u.Ref.BlockHash[0] = 5
		inputs = append(inputs, u)
	}
	policy := redemption.DefaultPolicy()
	policy.Enabled = true
	r := redemption.Request{ChainID: "naxa-v2-test", Genesis: *chaincfg.RegressionNetParams.GenesisHash, Owner: "test", Script: append([]byte{0x51, 32}, bytes.Repeat([]byte{9}, 32)...), GrossSat: 10000, MinReceiveSat: 8000, MaxFeeSat: 1000, Policy: policy, PolicyVersion: 1, CreatedHeight: 1, State: redemption.Locked}
	r.ClientID[0] = 1
	r.ID = redemption.RequestID(r)
	m := paymentMemory{}
	if _, _, e := redemption.CreateLocked(m, r, func() error { return nil }); e != nil {
		t.Fatal(e)
	}
	p, e := redemption.BuildUnsignedPlan(r, inputs, 1, 2)
	if e != nil {
		t.Fatal(e)
	}
	if e = redemption.ReservePlan(m, r.ID, p); e != nil {
		t.Fatal(e)
	}
	permit, e := redemption.Authorize(m, r.ID, p.ID, 2, 3)
	if e != nil {
		t.Fatal(e)
	}
	a, e := redemption.StartSignAttempt(m, r.ID, []uint16{1, 2}, 3, func(s uint16) bool { return s < 4 })
	if e != nil {
		t.Fatal(e)
	}
	c, _, e := redemption.ValidateAuthorizedContract(m, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	return PaymentV2{Version: 2, Contract: c, Permit: permit, Attempt: a}, outputs
}
func TestPaymentV2FullContractAndSessionBinding(t *testing.T) {
	p, outputs := paymentV2Fixture(t)
	for i, out := range outputs {
		p.InputIndex = uint32(i)
		raw, e := EncodePaymentV2(p)
		if e != nil {
			t.Fatal(e)
		}
		_, h, e := ValidatePaymentV2(raw, out)
		want, _ := redemption.InputDigest(p.Contract, uint32(i))
		if e != nil || h != want {
			t.Fatal("complete digest", e)
		}
		if e = ValidatePaymentBinding(raw, out, p.Attempt.SessionIDs[i], p.Permit.RootID, p.Permit.Epoch, p.Permit.RequiredSigners, p.Attempt.Signers, p.Contract.Plan.Inputs[i].Path); e != nil {
			t.Fatal(e)
		}
		if e = ValidatePaymentBinding(raw, out, [32]byte{99}, p.Permit.RootID, p.Permit.Epoch, p.Permit.RequiredSigners, p.Attempt.Signers, p.Contract.Plan.Inputs[i].Path); e == nil {
			t.Fatal("unbound session")
		}
		for _, mut := range []func(*PaymentV2){func(x *PaymentV2) { x.Contract.Plan.Inputs[0].AmountSat++ }, func(x *PaymentV2) { x.Permit.Epoch++ }, func(x *PaymentV2) { x.Attempt.SessionIDs[i][0] ^= 1 }, func(x *PaymentV2) { x.InputIndex = 2 }, func(x *PaymentV2) { x.Contract.Plan.FeeSat++ }, func(x *PaymentV2) { x.Contract.Request.ChainID = "fake" }} {
			var changed PaymentV2
			if json.Unmarshal(raw, &changed) != nil {
				t.Fatal("clone")
			}
			mut(&changed)
			bad, _ := json.Marshal(changed)
			if _, _, e = ValidatePaymentV2(bad, out); e == nil {
				t.Fatal("mutated full contract accepted")
			}
		}
	}
}
