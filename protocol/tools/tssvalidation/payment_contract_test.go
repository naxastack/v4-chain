package tssvalidation

import (
	"bytes"
	"github.com/btcsuite/btcd/wire"
	"testing"
)

func TestP6PaymentMutationMatrix(t *testing.T) {
	build := func() PaymentPlan {
		p, e := BuildPayment(FundingUTXO{Outpoint: wire.OutPoint{Index: 1}, AmountSat: 100000, Script: []byte{0x51}}, []byte{0x51}, []byte{0x52}, 50000, 2000)
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	for _, tc := range []struct {
		name string
		edit func(*wire.MsgTx)
	}{
		{"version", func(q *wire.MsgTx) { q.Version = 1 }}, {"locktime", func(q *wire.MsgTx) { q.LockTime = 1 }}, {"sequence", func(q *wire.MsgTx) { q.TxIn[0].Sequence = 0 }}, {"scriptsig", func(q *wire.MsgTx) { q.TxIn[0].SignatureScript = []byte{1} }}, {"recipient", func(q *wire.MsgTx) { q.TxOut[0].PkScript = []byte{0x53} }}, {"change", func(q *wire.MsgTx) { q.TxOut[1].PkScript = []byte{0x53} }}, {"change-value", func(q *wire.MsgTx) { q.TxOut[1].Value++ }}, {"nil-input", func(q *wire.MsgTx) { q.TxIn[0] = nil }}, {"nil-output", func(q *wire.MsgTx) { q.TxOut[0] = nil }}, {"extra-input", func(q *wire.MsgTx) { q.AddTxIn(wire.NewTxIn(&wire.OutPoint{}, nil, nil)) }}, {"extra-output", func(q *wire.MsgTx) { q.AddTxOut(wire.NewTxOut(1, []byte{0x51})) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := build()
			q := p.Tx.Copy()
			tc.edit(q)
			if VerifyPayment(p, q) == nil {
				t.Fatal("mutated transaction accepted")
			}
		})
	}
	p := build()
	p.Tx.TxOut[0].Value++
	p.AmountSat++
	p.ChangeSat--
	p.Tx.TxOut[1].Value--
	if VerifyPayment(p, p.Tx) == nil {
		t.Fatal("simultaneously mutated approval and transaction accepted")
	}
	p = build()
	p.Input.Script = []byte{0x53}
	if VerifyPayment(p, p.Tx) == nil {
		t.Fatal("prevout script mutation accepted")
	}
	for _, fee := range []int64{-1, 0, 49671, 100001, 1 << 62} {
		p := build()
		if _, e := BuildPayment(p.Input, []byte{0x51}, []byte{0x52}, 50000, fee); e == nil {
			t.Fatal("invalid fee/dust accepted")
		}
	}
	p = build()
	if _, e := BuildPayment(p.Input, []byte{0x51}, []byte{0x52}, 50000, 49670); e != nil {
		t.Fatal("exact change boundary rejected")
	}
	p = build()
	before := bytes.Clone(p.Input.Script)
	p.Tx.TxIn[0].Witness = wire.TxWitness{make([]byte, 64)}
	if e := VerifyPayment(p, p.Tx); e != nil || !bytes.Equal(before, p.Input.Script) {
		t.Fatal("witness altered unsigned approval")
	}
}
