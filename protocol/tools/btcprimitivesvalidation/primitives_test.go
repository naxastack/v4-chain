package btcprimitivesvalidation

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"testing"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
)

// Read verified module data, never a mutable reference repository or RPC endpoint.
func historicalBlocks(t *testing.T) []*btcutil.Block {
	t.Helper()
	base := os.Getenv("BTCD_TESTDATA")
	if base == "" {
		t.Fatal("BTCD_TESTDATA must identify btcd v0.24.2 blockchain/testdata")
	}
	raw, err := os.ReadFile(filepath.Join(base, "blk_0_to_14131.dat"))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	if hex.EncodeToString(digest[:]) != "2e0e722d5ebe84dbc2155d343ed805cab647cbf3a45c1e3ee39b2175439fdd6e" {
		t.Fatal("historical fixture SHA256 mismatch")
	}
	r := bytes.NewReader(raw)
	var blocks []*btcutil.Block
	for r.Len() > 0 {
		// This fixed upstream file is preallocated to 16 MiB. Accept only
		// all-zero padding after the expected historical block count.
		if len(blocks) == 14132 {
			if len(bytes.Trim(raw[len(raw)-r.Len():], "\x00")) != 0 {
				t.Fatal("nonzero data after final fixture block")
			}
			break
		}
		var network, length uint32
		if err := binary.Read(r, binary.LittleEndian, &network); err != nil {
			t.Fatal(err)
		}
		if err := binary.Read(r, binary.LittleEndian, &length); err != nil {
			t.Fatal(err)
		}
		if network != uint32(wire.MainNet) || length == 0 || length > 4_000_000 {
			t.Fatalf("invalid fixture frame: offset=%d blocks=%d network=%08x length=%d remaining=%d", len(raw)-r.Len()-8, len(blocks), network, length, r.Len())
		}
		data := make([]byte, length)
		if _, err := io.ReadFull(r, data); err != nil {
			t.Fatal(err)
		}
		body := bytes.NewReader(data)
		var msg wire.MsgBlock
		if err := msg.Deserialize(body); err != nil || body.Len() != 0 {
			t.Fatalf("block decode: %v, remaining %d", err, body.Len())
		}
		blocks = append(blocks, btcutil.NewBlock(&msg))
	}
	if len(blocks) != 14132 {
		t.Fatalf("got %d blocks; want 14132", len(blocks))
	}
	return blocks
}

func TestHistoricalMainnetPrimitiveAPIs(t *testing.T) {
	blocks := historicalBlocks(t)
	if blocks[0].Hash().String() != "000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f" {
		t.Fatal("unexpected genesis")
	}
	var previous chainhash.Hash
	totalWork := new(big.Int)
	for height, block := range blocks {
		header := &block.MsgBlock().Header
		if header.PrevBlock != previous {
			t.Fatalf("broken parent at %d", height)
		}
		if err := blockchain.CheckProofOfWork(block, chaincfg.MainNetParams.PowLimit); err != nil {
			t.Fatalf("PoW at %d: %v", height, err)
		}
		if header.Bits != 0x1d00ffff {
			t.Fatalf("fixture difficulty changed at %d", height)
		}
		if blockchain.CalcMerkleRoot(block.Transactions(), false) != header.MerkleRoot {
			t.Fatalf("Merkle root at %d", height)
		}
		totalWork.Add(totalWork, blockchain.CalcWork(header.Bits))
		previous = *block.Hash()
	}
	wantWork := new(big.Int).Mul(big.NewInt(4295032833), big.NewInt(14132))
	if totalWork.Cmp(wantWork) != 0 {
		t.Fatalf("work %s; want %s", totalWork, wantWork)
	}
	t.Logf("verified fixture blocks=%d tip=%s accumulated_work=%s", len(blocks), previous, totalWork)
}

func TestInvalidPrimitiveInputs(t *testing.T) {
	bad := *chaincfg.MainNetParams.GenesisBlock
	bad.Header.Bits = 0
	if err := blockchain.CheckProofOfWork(btcutil.NewBlock(&bad), chaincfg.MainNetParams.PowLimit); err == nil {
		t.Fatal("zero target accepted")
	}
	var truncated wire.MsgBlock
	if err := truncated.Deserialize(bytes.NewReader([]byte{1, 2, 3})); err == nil {
		t.Fatal("truncated block accepted")
	}
	tx := chaincfg.MainNetParams.GenesisBlock.Transactions[0].Copy()
	tx.TxOut[0].Value++
	if blockchain.CalcMerkleRoot([]*btcutil.Tx{btcutil.NewTx(tx)}, false) == chaincfg.MainNetParams.GenesisBlock.Header.MerkleRoot {
		t.Fatal("modified transaction retained Merkle root")
	}
}
