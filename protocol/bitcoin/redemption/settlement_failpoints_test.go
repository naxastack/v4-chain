package redemption

import (
	"bytes"
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"reflect"
	"testing"
)

type settlementDeleteFault struct {
	kv.Writer
	hit *bool
}

func (w settlementDeleteFault) Delete(key []byte) error {
	if err := w.Writer.Delete(key); err != nil {
		return err
	}
	*w.hit = true
	return errors.New("injected reservation delete failure")
}
func TestSettlementEveryEffectRollsBackAndRetriesOnce(t *testing.T) {
	for _, stage := range []string{"spend", "change", "burn", "reservation"} {
		t.Run(stage, func(t *testing.T) {
			m, r, _, raw, _, _ := funded(t, 15000)
			permit, _, _ := LoadPermit(m, r.ID)
			view, proof := chainAt(raw, 10, 11)
			before := memory{}
			for k, v := range m {
				before[k] = bytes.Clone(v)
			}
			hit := false
			err := atomic(m, func(w kv.Writer) error {
				fx := effects(w)
				spend, change, burn := fx.Spend, fx.Change, fx.Burn
				switch stage {
				case "spend":
					fx.Spend = func(u UTXO) error {
						if e := spend(u); e != nil {
							return e
						}
						hit = true
						return errors.New("after reserve decrease")
					}
				case "change":
					fx.Change = func(op classification.Outpoint, n uint64) error {
						if e := change(op, n); e != nil {
							return e
						}
						hit = true
						return errors.New("after change write")
					}
				case "burn":
					fx.Burn = func(n uint64) error {
						if e := burn(n); e != nil {
							return e
						}
						hit = true
						return errors.New("after supply decrease")
					}
				case "reservation":
					w = settlementDeleteFault{Writer: w, hit: &hit}
				}
				_, e := Settle(w, view, SettleRequest{PermitID: permit.ID, Raw: raw, Proof: proof, Depth: 2, Height: 4}, fx)
				return e
			})
			if err == nil || !hit || !reflect.DeepEqual(m, before) {
				t.Fatalf("%s failed to roll back every key: hit=%t err=%v", stage, hit, err)
			}
			for i := 0; i < 2; i++ {
				if e := atomic(m, func(w kv.Writer) error {
					_, e := Settle(w, view, SettleRequest{PermitID: permit.ID, Raw: raw, Proof: proof, Depth: 2, Height: 5}, effects(w))
					return e
				}); e != nil {
					t.Fatal(e)
				}
			}
			sum, e := issuance.Summary(m)
			if e != nil || sum.ReserveSat != 5000 || sum.SupplySat != 5000 || sum.UnissuedSat != 0 {
				t.Fatal("retry settled more than once", sum, e)
			}
		})
	}
}
