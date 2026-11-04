package scan

import (
	"context"
	"github.com/btcsuite/btcd/wire"
	"testing"
)

func TestPureSpendMixedInputsAndZeroValue(t *testing.T) {
	s, index, c, g := fixture(t)
	controlled := coinbase(10)
	external := coinbase(11)
	external.TxOut[0].PkScript = []byte{0x51}
	h1, b1 := block(g, controlled)
	h2, b2 := block(h1, external)
	s.blocks[h1] = b1
	s.blocks[h2] = b2
	s.heights[1] = h1
	s.heights[2] = h2
	s.previous[controlled.TxHash()] = Located{h1, 1}
	s.previous[external.TxHash()] = Located{h2, 2}
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: controlled.TxHash(), Index: 0}, nil, nil))
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: external.TxHash(), Index: 0}, nil, nil))
	tx.AddTxOut(wire.NewTxOut(0, script(2)))
	cb := coinbase(12)
	cb.TxOut[0].PkScript = []byte{0x51}
	h, b := block(h2, cb, tx)
	s.blocks[h] = b
	s.heights[3] = h
	r, e := Read(context.Background(), s, index, c, 3, &h2)
	if e != nil || len(r.Events) != 2 || len(r.Evidence) != 3 {
		t.Fatal(r, e)
	}
	if r.Events[0].Kind != Input || r.Events[1].AmountSat != 0 || r.Events[1].RegistrationID != 0 {
		t.Fatal(r.Events)
	}
	tx.TxOut[0].PkScript = []byte{0x51}
	h, b = block(h2, cb, tx)
	s.blocks[h] = b
	s.heights[3] = h
	r, e = Read(context.Background(), s, index, c, 3, &h2)
	if e != nil || len(r.Events) != 1 || r.Events[0].Kind != Input {
		t.Fatal(r, e)
	}
	delete(s.previous, external.TxHash())
	if r, e = Read(context.Background(), s, index, c, 3, &h2); e == nil || r != nil {
		t.Fatal("unknown external prevout silently accepted")
	}
}
func TestCancellationAndEvidenceBudget(t *testing.T) {
	s, index, c, g := fixture(t)
	h, b := block(g, coinbase(20))
	s.blocks[h] = b
	s.heights[1] = h
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r, e := Read(ctx, s, index, c, 1, &g); e == nil || r != nil {
		t.Fatal("cancelled scan succeeded")
	}
	c.MaxEvidenceBytes = 81
	if r, e := Read(context.Background(), s, index, c, 1, &g); e == nil || r != nil {
		t.Fatal("partial oversized result returned")
	}
}
