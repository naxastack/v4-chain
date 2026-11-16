package keeper

import (
	"bytes"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"testing"
)

func TestDepositScanStartIsSixAuthenticatedAncestors(t *testing.T) {
	ctx, k := fixture(t)
	initChain(t, ctx, k, params())
	chain := []wire.BlockHeader{chaincfg.RegressionNetParams.GenesisBlock.Header}
	var batch [][]byte
	for n := uint32(1); n <= 10; n++ {
		h := mine(chain[len(chain)-1], byte(n+30))
		chain = append(chain, h)
		batch = append(batch, raw(h))
	}
	if _, err := k.SubmitHeaders(ctx, batch); err != nil {
		t.Fatal(err)
	}
	for _, height := range []uint32{0, 5, 6, 7, 10} {
		hash := chain[height].BlockHash()
		got, err := k.selectDepositScanStart(ctx, registry.Point{Height: height, Hash: hash[:]})
		want := uint32(0)
		if height > 6 {
			want = height - 6
		}
		expected := chain[want].BlockHash()
		if err != nil || got.Height != want || !bytes.Equal(got.Hash, expected[:]) {
			t.Fatal(height, got, err)
		}
	}
}
