package redemption

import (
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"testing"
)

func TestMultipleDisplacementsKeepPauseUntilAllResolved(t *testing.T) {
	m, r, p, raw, _, key := funded(t, 15000)
	r2, inputs := fixture()
	r2.ClientID[0] = 2
	r2.ID = RequestID(r2)
	u := inputs[0]
	u.Outpoint.TxID[0] = 2
	u.Ref.TxID = u.Outpoint.TxID
	u.AmountSat = 10000
	u.Script = p.Inputs[0].Script
	p2, err := BuildUnsignedPlan(r2, []UTXO{u}, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if p2.ChangeSat != 0 {
		t.Fatal("zero-change fixture")
	}
	cfg := issuance.TestConfig()
	cfg.Enabled = true
	if err = atomic(m, func(w kv.Writer) error {
		credit := issuance.Plan{Outpoint: u.Outpoint, Recipient: r2.Owner, AmountSat: int64(u.AmountSat), Ref: evidence.Ref{Genesis: r2.Genesis, BlockHash: u.Ref.BlockHash, TxID: u.Outpoint.TxID}, RuleVersion: 1}
		if _, e := issuance.Credit(w, cfg, credit, 1, func(w kv.Writer, p issuance.Plan) error { return issuance.ConsumeMintAuthorization(w, p) }); e != nil {
			return e
		}
		if _, _, e := CreateLocked(w, r2, func() error { return nil }); e != nil {
			return e
		}
		if e := ReservePlan(w, r2.ID, p2); e != nil {
			return e
		}
		_, e := Authorize(w, r2.ID, p2.ID, 2, 3)
		return e
	}); err != nil {
		t.Fatal(err)
	}
	permit, _, _ := LoadPermit(m, r.ID)
	second, _, _ := LoadPermit(m, r2.ID)
	raw2 := signPlan(t, p2, key, nil)
	view1, proof1 := chainAt(raw, 10, 11)
	view2, proof2 := chainAt(raw2, 12, 13)
	settle := func(id [32]byte, body []byte, view headerChain, proof evidence.Request) {
		t.Helper()
		if err := atomic(m, func(w kv.Writer) error {
			if _, e := Settle(w, view, SettleRequest{PermitID: id, Raw: body, Proof: proof, Depth: 2, Height: 4}, effects(w)); e != nil {
				return e
			}
			count, e := DisplacedCount(w)
			if e != nil {
				return e
			}
			return issuance.ReconcileSettlementPause(w, count)
		}); err != nil {
			t.Fatal(err)
		}
	}
	settle(permit.ID, raw, view1, proof1)
	settle(second.ID, raw2, view2, proof2)
	for _, v := range []struct {
		id    [32]byte
		proof evidence.Request
	}{{permit.ID, proof1}, {second.ID, proof2}} {
		if err := atomic(m, func(w kv.Writer) error {
			for i := 0; i < 2; i++ {
				if e := Displace(w, v.id, v.proof.BlockHash, func(op classification.Outpoint) error {
					return issuance.ReleaseControlledChange(w, op, "settlement_displaced")
				}); e != nil {
					return e
				}
			}
			count, e := DisplacedCount(w)
			if e != nil {
				return e
			}
			return issuance.ReconcileSettlementPause(w, count)
		}); err != nil {
			t.Fatal(err)
		}
	}
	count, err := DisplacedCount(m)
	if err != nil || count != 2 {
		t.Fatal("displacement count", count, err)
	}
	if err = ValidateState(m); err != nil {
		t.Fatal("displaced audit", err)
	}
	settle(permit.ID, raw, view1, proof1)
	count, _ = DisplacedCount(m)
	sum, _ := issuance.Summary(m)
	if count != 1 || !sum.Paused || sum.Reason != "settlement_displaced" || sum.ReserveSat != 5000 || sum.SupplySat != 5000 {
		t.Fatal("one restore hid unresolved zero-change displacement", count, sum)
	}
	settle(permit.ID, raw, view1, proof1)
	count, _ = DisplacedCount(m)
	if count != 1 {
		t.Fatal("repeat restore decremented twice", count)
	}
	settle(second.ID, raw2, view2, proof2)
	count, _ = DisplacedCount(m)
	sum, _ = issuance.Summary(m)
	if count != 0 || sum.Paused || sum.ReserveSat != 5000 || sum.SupplySat != 5000 || sum.UnissuedSat != 0 {
		t.Fatal("final restore burned or failed to clear pause", count, sum)
	}
	if err = ValidateState(m); err != nil {
		t.Fatal("restored audit", err)
	}
	bad := memory{}
	for k, v := range m {
		bad[k] = append([]byte(nil), v...)
	}
	if err = save(bad, displacedCountKey, uint64(1)); err != nil {
		t.Fatal(err)
	}
	if ValidateState(bad) == nil {
		t.Fatal("inconsistent displacement count accepted by audit")
	}
}
