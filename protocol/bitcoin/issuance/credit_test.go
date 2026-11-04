package issuance

import (
	"bytes"
	"errors"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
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
func h(n byte) (out chainhash.Hash) { out[0] = n; return }
func plan() Plan {
	g := *chaincfg.RegressionNetParams.GenesisHash
	return Plan{Outpoint: classification.Outpoint{Genesis: g, TxID: h(1), Vout: 0}, Recipient: "alice", AmountSat: 1000, Ref: evidence.Ref{Genesis: g, BlockHash: h(2), TxID: h(1)}, RuleVersion: 1}
}
func mint(w kv.Writer, p Plan) error {
	if err := ConsumeMintAuthorization(w, p); err != nil {
		return err
	}
	return w.Put([]byte("test/bank"), []byte("1000"))
}
func TestCreditAtomicReplayAndSource(t *testing.T) {
	m := memory{}
	p := plan()
	cfg := TestConfig()
	cfg.Enabled = true
	run := func(height int64) (CreditRecord, error) {
		var out CreditRecord
		err := atomic(m, func(w kv.Writer) error { var e error; out, e = Credit(w, cfg, p, height, mint); return e })
		return out, err
	}
	got, err := run(1)
	if err != nil || got.AlreadyCredited {
		t.Fatalf("%+v %v", got, err)
	}
	s, err := Summary(m)
	if err != nil || s.ReserveSat != 1000 || s.SupplySat != 1000 || s.UnissuedSat != 0 {
		t.Fatalf("%+v %v", s, err)
	}
	cfg.Enabled = false
	p.Ref.BlockHash = h(9)
	p.RuleVersion = 2
	got, err = run(101)
	if err != nil || !got.AlreadyCredited || got.Plan.Ref.BlockHash != h(2) {
		t.Fatalf("replay %+v %v", got, err)
	}
}
func TestCreditRollbackAtBankAndPause(t *testing.T) {
	m := memory{}
	cfg := TestConfig()
	cfg.Enabled = true
	p := plan()
	failure := errors.New("send failure")
	err := atomic(m, func(w kv.Writer) error {
		_, e := Credit(w, cfg, p, 1, func(w kv.Writer, p Plan) error {
			if e := mint(w, p); e != nil {
				return e
			}
			return failure
		})
		return e
	})
	if !errors.Is(err, failure) || len(m) != 0 {
		t.Fatalf("rollback %v %+v", err, m)
	}
	if err = atomic(m, func(w kv.Writer) error { _, e := Credit(w, cfg, p, 1, mint); return e }); err != nil {
		t.Fatal(err)
	}
	if err = atomic(m, func(w kv.Writer) error { return InvalidateSource(w, p.Outpoint, "known_spent") }); err != nil {
		t.Fatal(err)
	}
	s, _ := Summary(m)
	if !s.Paused || s.SupplySat != 1000 || s.ReserveSat != 0 || s.DeficitSat != 1000 {
		t.Fatalf("%+v", s)
	}
	p.Outpoint.Vout = 1
	if err = atomic(m, func(w kv.Writer) error { _, e := Credit(w, cfg, p, 2, mint); return e }); !errors.Is(err, ErrPaused) {
		t.Fatal(err)
	}
}
func TestLimitsAndConfiguration(t *testing.T) {
	cfg := TestConfig()
	if cfg.Enabled {
		t.Fatal("default enabled")
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	cfg.Binding.AssetID = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("USDC accepted")
	}
	cfg = TestConfig()
	cfg.Enabled = true
	cfg.Limits.PerOutputSat = 1000
	cfg.Limits.PerBlockSat = 1000
	cfg.Limits.WindowSat = 2000
	m := memory{}
	p := plan()
	apply := func(height int64) error {
		return atomic(m, func(w kv.Writer) error { _, e := Credit(w, cfg, p, height, mint); return e })
	}
	if err := apply(100); err != nil {
		t.Fatal(err)
	}
	p.Outpoint.Vout++
	if err := apply(100); !errors.Is(err, ErrLimit) {
		t.Fatalf("block limit %v", err)
	}
	if err := apply(101); err != nil {
		t.Fatalf("window rollover %v", err)
	}
}
func TestPlanBindingAndUnitBounds(t *testing.T) {
	cfg := TestConfig()
	p := plan()
	for _, amount := range []int64{0, -1, classification.MaxMoneySat + 1} {
		p.AmountSat = amount
		if err := p.Validate(cfg); err == nil {
			t.Fatalf("amount %d", amount)
		}
	}
	p = plan()
	p.Ref.TxID = h(99)
	if err := p.Validate(cfg); err == nil {
		t.Fatal("wrong txid")
	}
}
