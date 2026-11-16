package redemption

import (
	"bytes"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"testing"
)

func fixture() (Request, []UTXO) {
	p := DefaultPolicy()
	p.Enabled = true
	r := Request{ChainID: "naxa-test", Genesis: *chaincfg.RegressionNetParams.GenesisHash, Owner: "owner", GrossSat: 10000, MinReceiveSat: 8000, MaxFeeSat: 1000, Script: append([]byte{0x51, 0x20}, bytes.Repeat([]byte{2}, 32)...), Policy: p, PolicyVersion: 1, CreatedHeight: 1, State: Locked}
	r.ClientID[0] = 1
	r.ID = RequestID(r)
	u := UTXO{AmountSat: 15000, Script: append([]byte{0x51, 0x20}, bytes.Repeat([]byte{3}, 32)...), Path: []uint32{0, 1}, Epoch: 1}
	u.Outpoint = classification.Outpoint{Genesis: r.Genesis, Vout: 1}
	u.Outpoint.TxID[0] = 1
	u.CommitteeHash[0] = 4
	u.Ref.Genesis = r.Genesis
	u.Ref.TxID = u.Outpoint.TxID
	u.Ref.BlockHash[0] = 5
	u.RootID[0] = 2
	u.WalletID[0] = 3
	return r, []UTXO{u}
}
func TestPlanContract(t *testing.T) {
	r, u := fixture()
	p, e := BuildUnsignedPlan(r, u, 1, 2)
	if e != nil {
		t.Fatal(e)
	}
	if p.ReceiveSat+p.FeeSat != r.GrossSat || p.ChangeSat != 5000 {
		t.Fatal("amounts")
	}
	if e = ValidateUnsignedPlan(r, p); e != nil {
		t.Fatal(e)
	}
	for _, mut := range []func(*Plan){func(p *Plan) { p.FeeSat++ }, func(p *Plan) { p.Inputs[0].AmountSat++ }, func(p *Plan) { p.UnsignedTx[4] ^= 1 }, func(p *Plan) { p.Inputs[0].Path[1]++ }} {
		q := clonePlan(p)
		mut(&q)
		if ValidateUnsignedPlan(r, q) == nil {
			t.Fatal("tamper accepted")
		}
	}
	if _, e = BuildUnsignedPlan(r, append(u, u...), 1, 2); e == nil {
		t.Fatal("duplicate input")
	}
	u[0].AmountSat = 10001
	if _, e = BuildUnsignedPlan(r, u, 1, 2); e == nil {
		t.Fatal("dust")
	}
}
func TestLimitsAndFee(t *testing.T) {
	r, u := fixture()
	for _, rate := range []uint64{0, 101, ^uint64(0)} {
		if _, e := BuildUnsignedPlan(r, u, rate, 2); e == nil {
			t.Fatal("rate")
		}
	}
	r.MaxFeeSat = 1
	if _, e := BuildUnsignedPlan(r, u, 1, 2); e == nil {
		t.Fatal("fee cap")
	}
	r, u = fixture()
	r.MinReceiveSat = r.GrossSat
	if ValidateRequest(r) == nil {
		t.Fatal("receive")
	}
}
