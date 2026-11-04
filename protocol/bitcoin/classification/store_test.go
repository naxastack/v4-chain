package classification

import (
	"bytes"
	"errors"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

type memory map[string][]byte

func (m memory) Get(k []byte) ([]byte, error) { return bytes.Clone(m[string(k)]), nil }
func (m memory) Put(k, v []byte) error        { m[string(k)] = bytes.Clone(v); return nil }
func (m memory) Delete(k []byte) error        { delete(m, string(k)); return nil }
func update(m memory, f func(kv.Writer) error) error {
	next := memory{}
	for k, v := range m {
		next[k] = bytes.Clone(v)
	}
	if e := f(next); e != nil {
		return e
	}
	clear(m)
	for k, v := range next {
		m[k] = v
	}
	return nil
}
func TestEffectsIdempotenceAndRollback(t *testing.T) {
	tx, c := fixture()
	ref := evidence.Ref{Genesis: c.Genesis, BlockHash: c.Position.BlockHash, TxID: tx.TxHash(), TxIndex: c.Position.TxIndex}
	effects, err := BuildEffects(tx, ref, c.Position.Height, c.Limits)
	if err != nil {
		t.Fatal(err)
	}
	m := memory{}
	limits := DefaultFactLimits()
	if err = update(m, func(w kv.Writer) error { return ApplyEffects(w, effects, limits) }); err != nil {
		t.Fatal(err)
	}
	size := len(m)
	if err = update(m, func(w kv.Writer) error { return ApplyEffects(w, effects, limits) }); err != nil || len(m) != size {
		t.Fatalf("duplicate %v", err)
	}
	out, found, err := LoadOutput(m, effects.Outputs[0].Outpoint)
	if err != nil || !found || out.AmountSat != 1000 || len(out.Positions) != 1 {
		t.Fatalf("%+v %v", out, err)
	}
	spends, err := LoadSpendRefs(m, c.Inputs[0].Prev)
	if err != nil || len(spends) != 1 || spends[0].Evidence != ref {
		t.Fatalf("%+v %v", spends, err)
	}
	effects.Outputs[0].AmountSat++
	if err = update(m, func(w kv.Writer) error { return ApplyEffects(w, effects, limits) }); !errors.Is(err, ErrState) || len(m) != size {
		t.Fatalf("conflict %v", err)
	}
}
func TestFactBudgetRollbackAndPositionHistory(t *testing.T) {
	tx, c := fixture()
	ref := evidence.Ref{Genesis: c.Genesis, BlockHash: c.Position.BlockHash, TxID: tx.TxHash(), TxIndex: 1}
	effects, _ := BuildEffects(tx, ref, 102, c.Limits)
	m := memory{}
	l := DefaultFactLimits()
	l.MaxRecords = 1
	if err := update(m, func(w kv.Writer) error { return ApplyEffects(w, effects, l) }); !errors.Is(err, ErrBudget) || len(m) != 0 {
		t.Fatalf("budget: %v %d", err, len(m))
	}
	l = DefaultFactLimits()
	if err := update(m, func(w kv.Writer) error { return ApplyEffects(w, effects, l) }); err != nil {
		t.Fatal(err)
	}
	ref.BlockHash = hash(9)
	effects, _ = BuildEffects(tx, ref, 103, c.Limits)
	if err := update(m, func(w kv.Writer) error { return ApplyEffects(w, effects, l) }); err != nil {
		t.Fatal(err)
	}
	got, _, _ := LoadOutput(m, effects.Outputs[0].Outpoint)
	if len(got.Positions) != 2 {
		t.Fatalf("%+v", got)
	}
	l.MaxPositions = 2
	ref.BlockHash = hash(10)
	effects, _ = BuildEffects(tx, ref, 104, c.Limits)
	if err := update(m, func(w kv.Writer) error { return ApplyEffects(w, effects, l) }); !errors.Is(err, ErrBudget) {
		t.Fatalf("positions: %v", err)
	}
}
