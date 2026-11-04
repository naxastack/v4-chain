package classification

import (
	"errors"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
)

func hash(n byte) (h chainhash.Hash) { h[0] = n; return }
func fixture() (*wire.MsgTx, Context) {
	tx := wire.NewMsgTx(2)
	prev := wire.OutPoint{Hash: hash(1), Index: 0}
	tx.AddTxIn(wire.NewTxIn(&prev, nil, nil))
	tx.AddTxOut(wire.NewTxOut(1000, []byte{0, 20, 1}))
	c := Context{
		Genesis: *chaincfg.RegressionNetParams.GenesisHash, RuleVersion: 1,
		Position:  evidence.Position{BlockHash: hash(3), Height: 102, TxIndex: 1},
		TipHeight: 103, MinConfirmations: 2, MinimumSat: 1000, Limits: DefaultLimits(),
		Registry: RegistrySnapshot{Complete: true, Bindings: []Binding{{Script: []byte{0, 20, 1}, Recipient: "alice", Registered: true, CheckpointHeight: 101, CheckpointCanonical: true}}},
	}
	c.Inputs = []InputFact{{Prev: Outpoint{c.Genesis, prev.Hash, 0}, AmountSat: 2000, Script: []byte{0x51}, Position: evidence.Position{BlockHash: hash(2), Height: 100}}}
	return tx, c
}
func has(d OutputDecision, r Reason) bool {
	for _, x := range d.Reasons {
		if x == r {
			return true
		}
	}
	return false
}
func TestClassifyExternalOutputs(t *testing.T) {
	tx, c := fixture()
	tx.AddTxOut(wire.NewTxOut(1, []byte{0x51}))
	got, err := ClassifyTransaction(tx, c)
	if err != nil || got.Kind != External || got.FeeSat != 999 || !got.FeeKnown || !got.Outputs[0].EligibleForCreditChecks || got.Outputs[1].EligibleForCreditChecks {
		t.Fatalf("result=%+v err=%v", got, err)
	}
}
func TestControlledAndMixedNeverEligible(t *testing.T) {
	for _, mixed := range []bool{false, true} {
		tx, c := fixture()
		c.Registry.ControlScripts = [][]byte{{0x51}}
		if mixed {
			p := wire.OutPoint{Hash: hash(4)}
			tx.AddTxIn(wire.NewTxIn(&p, nil, nil))
			c.Inputs = append(c.Inputs, InputFact{Prev: Outpoint{c.Genesis, p.Hash, 0}, AmountSat: 1000, Script: []byte{0x52}, Position: c.Inputs[0].Position})
		}
		got, err := ClassifyTransaction(tx, c)
		want := Controlled
		if mixed {
			want = Mixed
		}
		if err != nil || got.Kind != want || got.Outputs[0].EligibleForCreditChecks {
			t.Fatalf("result=%+v err=%v", got, err)
		}
	}
}
func TestUnknownInputsAndControlDomain(t *testing.T) {
	tx, c := fixture()
	c.Inputs = nil
	got, err := ClassifyTransaction(tx, c)
	if err != nil || got.Kind != Unknown || got.Outputs[0].EligibleForCreditChecks {
		t.Fatalf("missing: %+v %v", got, err)
	}
	tx, c = fixture()
	c.Registry.Complete = false
	got, err = ClassifyTransaction(tx, c)
	if err != nil || got.Kind != Unknown {
		t.Fatalf("registry: %+v %v", got, err)
	}
	tx, c = fixture()
	c.Inputs[0].Prev.Vout = 4
	if _, err = ClassifyTransaction(tx, c); !errors.Is(err, ErrMaterial) {
		t.Fatalf("wrong prevout: %v", err)
	}
	tx, c = fixture()
	c.Registry.Bindings = append(c.Registry.Bindings, Binding{Script: []byte{0x51}})
	got, err = ClassifyTransaction(tx, c)
	if err != nil || got.Kind != Controlled {
		t.Fatalf("approved script: %+v %v", got, err)
	}
}
func TestCheckpointConfirmationsAndKnownSpend(t *testing.T) {
	cases := []struct {
		name   string
		change func(*Context)
		reason Reason
	}{
		{"checkpoint", func(c *Context) { c.Registry.Bindings[0].CheckpointHeight = 102 }, BeforeEffectiveCheckpoint},
		{"orphan checkpoint", func(c *Context) { c.Registry.Bindings[0].CheckpointCanonical = false }, BeforeEffectiveCheckpoint},
		{"depth", func(c *Context) { c.TipHeight = 102 }, PendingConfirmations},
		{"disputed", func(c *Context) { c.Registry.Bindings[0].Disputed = true }, UnregisteredOrDisputed},
		{"spent", func(c *Context) { tx, _ := fixture(); c.KnownSpent = []Outpoint{{c.Genesis, tx.TxHash(), 0}} }, KnownSpent},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx, c := fixture()
			tc.change(&c)
			got, err := ClassifyTransaction(tx, c)
			if err != nil || got.Outputs[0].EligibleForCreditChecks || !has(got.Outputs[0], tc.reason) {
				t.Fatalf("%+v %v", got, err)
			}
		})
	}
}
func TestAmountsAndBounds(t *testing.T) {
	for _, n := range []int64{0, 999, 1000} {
		tx, c := fixture()
		tx.TxOut[0].Value = n
		got, err := ClassifyTransaction(tx, c)
		if err != nil || got.Outputs[0].EligibleForCreditChecks != (n >= 1000) {
			t.Fatalf("n=%d %+v %v", n, got, err)
		}
	}
	for _, n := range []int64{-1, MaxMoneySat + 1, 3000} {
		tx, c := fixture()
		tx.TxOut[0].Value = n
		if _, err := ClassifyTransaction(tx, c); err == nil {
			t.Fatalf("accepted amount %d", n)
		}
	}
	tx, c := fixture()
	tx.AddTxIn(tx.TxIn[0])
	c.Inputs = append(c.Inputs, c.Inputs[0])
	if _, err := ClassifyTransaction(tx, c); err == nil {
		t.Fatal("duplicate input accepted")
	}
	tx, c = fixture()
	c.Limits.MaxOutputs = 0
	if _, err := ClassifyTransaction(tx, c); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
}
func TestCoinbaseAndMaturity(t *testing.T) {
	tx, c := fixture()
	tx.TxIn[0].PreviousOutPoint = wire.OutPoint{Index: 0xffffffff}
	tx.TxIn[0].SignatureScript = []byte{1, 1}
	c.Inputs = nil
	got, err := ClassifyTransaction(tx, c)
	if err != nil || got.Kind != Coinbase || !has(got.Outputs[0], CoinbaseUnsupported) {
		t.Fatalf("%+v %v", got, err)
	}
	tx, c = fixture()
	c.Inputs[0].Coinbase = true
	if _, err = ClassifyTransaction(tx, c); err == nil {
		t.Fatal("immature coinbase prevout accepted")
	}
	c.Inputs[0].Position.Height = 2
	got, err = ClassifyTransaction(tx, c)
	if err != nil || !got.Outputs[0].EligibleForCreditChecks {
		t.Fatalf("mature: %+v %v", got, err)
	}
}
func TestPositionAndDomain(t *testing.T) {
	tx, c := fixture()
	c.Inputs[0].Position = c.Position
	if _, err := ClassifyTransaction(tx, c); !errors.Is(err, ErrMaterial) {
		t.Fatal(err)
	}
	tx, c = fixture()
	c.Genesis = hash(99)
	if _, err := ClassifyTransaction(tx, c); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
}
