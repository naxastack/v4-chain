package scan

import (
	"context"
	"errors"
	"testing"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
)

type contextualSource struct {
	*memorySource
	called bool
}

func (s *contextualSource) LocateBefore(_ context.Context, _ chainhash.Hash, height int64, index uint32) (Located, error) {
	s.called = true
	if height != 2 || index != 1 {
		return Located{}, errors.New("wrong spend context")
	}
	return Located{}, errors.New("ambiguous history")
}
func (s *contextualSource) Locate(context.Context, chainhash.Hash) (Located, error) {
	panic("context-free resolution used")
}

func TestSpendContextRequiredWhenSupported(t *testing.T) {
	base, index, c, g := fixture(t)
	ph, raw := block(g, coinbase(1))
	base.heights[1] = ph
	base.blocks[ph] = raw
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: coinbase(1).TxHash()}, nil, nil))
	tx.AddTxOut(wire.NewTxOut(1, script(1)))
	h, raw := block(ph, coinbase(2), tx)
	base.heights[2] = h
	base.blocks[h] = raw
	s := &contextualSource{memorySource: base}
	result, err := Read(context.Background(), s, index, c, 2, &ph)
	if err == nil || result != nil || !s.called {
		t.Fatal("ambiguous prevout did not fail closed", result, err)
	}
}
