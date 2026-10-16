package btcprimitivesvalidation

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"math/big"
	"os"
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/wire"
)

func TestContinuousHistoricalRetarget(t *testing.T) {
	raw, err := os.ReadFile("testdata/mainnet-retarget/30240-32255.hex")
	if err != nil {
		t.Fatal(err)
	}
	if got := sha256.Sum256(raw); hex.EncodeToString(got[:]) != "5127c3f906e1c45889e6c81302d1d767396923446c881603c4abe18640f41ecf" {
		t.Fatal("historical input digest changed")
	}
	data, err := hex.DecodeString(string(raw))
	if err != nil || len(data) != 2016*80 {
		t.Fatalf("historical encoding/size: %v", err)
	}
	sparse := realRetargetHeaders(t)
	var tip *headerNode
	work := new(big.Int)
	for i := 0; i <= 2016; i++ {
		var header wire.BlockHeader
		if i == 2016 {
			header = sparse[32256].header
		} else if err := header.Deserialize(bytes.NewReader(data[i*80 : (i+1)*80])); err != nil {
			t.Fatal(err)
		}
		if i == 0 && header.BlockHash() != sparse[30240].header.BlockHash() {
			t.Fatal("start anchor mismatch")
		}
		if tip != nil && header.PrevBlock != tip.header.BlockHash() {
			t.Fatalf("broken parent at %d", 30240+i)
		}
		if err := blockchain.CheckBlockHeaderSanity(&header, mainnetContext{}.ChainParams().PowLimit, fixedTimeSource{time.Unix(1262153464, 0)}, blockchain.BFNone); err != nil {
			t.Fatal(err)
		}
		// The initial anchor has no previous epoch here. After eleven parents,
		// both MTP and contextual difficulty are evaluated without sparse gaps.
		if i >= 11 {
			if err := blockchain.CheckBlockHeaderContext(&header, tip, blockchain.BFNone, mainnetContext{}, true); err != nil {
				t.Fatalf("context at %d: %v", 30240+i, err)
			}
		}
		work.Add(work, blockchain.CalcWork(header.Bits))
		tip = &headerNode{height: int32(30240 + i), header: header, parent: tip}
	}
	if tip.height != 32256 || tip.header.BlockHash() != sparse[32256].header.BlockHash() {
		t.Fatal("end anchor mismatch")
	}
	t.Logf("2017 linked headers; interval work=%s; initial anchor is an external fixture assumption", work)
	// Parent linkage is not checked by the context primitive itself. The caller
	// must perform that check; never describe context-only success as full SPV.
	bad := tip.header
	bad.PrevBlock[0] ^= 1
	if bad.PrevBlock == tip.parent.header.BlockHash() {
		t.Fatal("parent mutation not detected")
	}
}
