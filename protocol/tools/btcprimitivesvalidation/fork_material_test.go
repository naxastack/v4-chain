package btcprimitivesvalidation

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
)

func TestCoreGeneratedForkMaterial(t *testing.T) {
	raw, err := os.ReadFile("testdata/regtest-fork.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Genesis string   `json:"genesis"`
		Anchor  string   `json:"anchor"`
		A       []string `json:"a"`
		B       []string `json:"b"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Genesis != chaincfg.RegressionNetParams.GenesisHash.String() || len(fixture.A) != 3 || len(fixture.B) != 5 {
		t.Fatal("wrong fork fixture network/shape")
	}
	decode := func(encoded string) wire.BlockHeader {
		data, err := hex.DecodeString(encoded)
		if err != nil || len(data) != 80 {
			t.Fatal("invalid header encoding")
		}
		var header wire.BlockHeader
		if err := header.Deserialize(bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
		if err := blockchain.CheckBlockHeaderSanity(&header, chaincfg.RegressionNetParams.PowLimit, fixedTimeSource{time.Unix(2000000000, 0)}, blockchain.BFNone); err != nil {
			t.Fatal(err)
		}
		return header
	}
	anchor := decode(fixture.Anchor)
	var tips [2]wire.BlockHeader
	var sums [2]*big.Int
	for branch, encoded := range [][]string{fixture.A, fixture.B} {
		previous := anchor
		sums[branch] = new(big.Int)
		for _, entry := range encoded {
			header := decode(entry)
			if header.PrevBlock != previous.BlockHash() {
				t.Fatal("broken fork parent")
			}
			sums[branch].Add(sums[branch], blockchain.CalcWork(header.Bits))
			previous = header
		}
		tips[branch] = previous
	}
	if tips[0].BlockHash() == tips[1].BlockHash() || sums[1].Cmp(sums[0]) <= 0 {
		t.Fatal("expected distinct forks with greater B work")
	}
	if blockchain.CalcWork(decode(fixture.A[0]).Bits).Cmp(blockchain.CalcWork(decode(fixture.B[0]).Bits)) != 0 {
		t.Fatal("equal-length regtest prefixes should tie in work")
	}
	t.Logf("valid PoW forks: A work=%s, B work=%s; naxa fork selection remains D11", sums[0], sums[1])
}
