package tssvalidation

import (
	"context"
	"testing"

	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
)

func TestPaymentContract(t *testing.T) {
	in := FundingUTXO{AmountSat: 100000, Script: []byte{0x51}, Outpoint: wire.OutPoint{Index: 1}}
	p, e := BuildPayment(in, []byte{0x51}, []byte{0x51}, 50000, 2000)
	if e != nil {
		t.Fatal(e)
	}
	if e := VerifyPayment(p, p.Tx); e != nil {
		t.Fatal(e)
	}
	bad := p.Tx.Copy()
	bad.TxOut[0].Value++
	if VerifyPayment(p, bad) == nil {
		t.Fatal("changed amount accepted")
	}
	bad = p.Tx.Copy()
	bad.TxIn[0].PreviousOutPoint.Index++
	if VerifyPayment(p, bad) == nil {
		t.Fatal("changed input accepted")
	}
	for _, n := range []int64{-1, 0, 100000, 1 << 62} {
		if _, e := BuildPayment(in, []byte{0x51}, []byte{0x51}, n, 2000); e == nil {
			t.Fatal("invalid amount accepted")
		}
	}
}

func TestOfflineTaprootPayment(t *testing.T) {
	f, e := RunFixture([]party.ID{"A", "B", "C"}, 2)
	if e != nil {
		t.Fatal(e)
	}
	path, e := DerivePath(f.Root(), []uint32{0, 1})
	if e != nil {
		t.Fatal(e)
	}
	out, e := BuildOutput(path)
	if e != nil {
		t.Fatal(e)
	}
	s, e := PrepareSigners(f, path, out)
	if e != nil {
		t.Fatal(e)
	}
	p, e := BuildPayment(FundingUTXO{Outpoint: wire.OutPoint{Index: 1}, AmountSat: 100000, Script: out.Script}, out.Script, out.Script, 50000, 2000)
	if e != nil {
		t.Fatal(e)
	}
	digest, e := PaymentHash(p)
	if e != nil {
		t.Fatal(e)
	}
	sig, e := RunThresholdSign(context.Background(), s, []party.ID{"A", "B"}, digest)
	if e != nil {
		t.Fatal(e)
	}
	p.Tx.TxIn[0].Witness = wire.TxWitness{sig[:]}
	check := func(tx *wire.MsgTx, amount int64) error {
		prev := txscript.NewMultiPrevOutFetcher(map[wire.OutPoint]*wire.TxOut{p.Input.Outpoint: wire.NewTxOut(amount, out.Script)})
		cache := txscript.NewTxSigHashes(tx, prev)
		vm, e := txscript.NewEngine(out.Script, tx, 0, txscript.StandardVerifyFlags, nil, cache, amount, prev)
		if e != nil {
			return e
		}
		return vm.Execute()
	}
	if e := check(p.Tx, 100000); e != nil {
		t.Fatal(e)
	}
	bad := p.Tx.Copy()
	bad.TxIn[0].Witness[0][0] ^= 1
	if check(bad, 100000) == nil {
		t.Fatal("bad witness accepted")
	}
	if check(p.Tx, 100001) == nil {
		t.Fatal("wrong prevout amount accepted")
	}
	bad = p.Tx.Copy()
	bad.TxIn[0].Witness[0] = append(bad.TxIn[0].Witness[0], 0)
	if check(bad, 100000) == nil {
		t.Fatal("65-byte default sighash accepted")
	}
}
