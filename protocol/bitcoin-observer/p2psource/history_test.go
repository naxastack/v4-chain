package p2psource

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
)

type historyFixture struct {
	raw  []byte
	fail bool
}

func (f *historyFixture) Hash(context.Context, int64) (chainhash.Hash, error) {
	if f.fail {
		return chainhash.Hash{1}, nil
	}
	return *chaincfg.RegressionNetParams.GenesisHash, nil
}
func (f *historyFixture) Block(context.Context, chainhash.Hash) ([]byte, error) {
	if len(f.raw) == 0 {
		return nil, errors.New("missing full block")
	}
	return f.raw, nil
}
func TestHistoryMissingAmbiguousAndReorg(t *testing.T) {
	var raw bytes.Buffer
	_ = chaincfg.RegressionNetParams.GenesisBlock.Serialize(&raw)
	f := &historyFixture{raw: raw.Bytes()}
	h := newHistory(f)
	id := chaincfg.RegressionNetParams.GenesisBlock.Transactions[0].TxHash()
	if _, err := h.locate(context.Background(), id, 1); err != nil {
		t.Fatal(err)
	}
	h.positions[id] = append(h.positions[id], scan.Located{Height: 0, BlockHash: chainhash.Hash{2}})
	if _, err := h.locate(context.Background(), id, 1); err == nil {
		t.Fatal("duplicate position guessed")
	}
	f.fail = true
	if _, err := h.locate(context.Background(), id, 1); err == nil {
		t.Fatal("reorg ignored")
	}
	if _, err := newHistory(&historyFixture{}).locate(context.Background(), id, 1); err == nil {
		t.Fatal("missing history accepted")
	}
	if _, err := h.locate(context.Background(), id, 4097); err == nil {
		t.Fatal("history budget ignored")
	}
}
