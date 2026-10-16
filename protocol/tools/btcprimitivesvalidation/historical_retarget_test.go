package btcprimitivesvalidation

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/wire"
)

// This sparse adapter fails closed on missing history. It never manufactures
// intermediate headers. Only the retarget ancestor and eleven MTP parents are
// available; this is not a full-chain or fork-choice implementation.
type sparseHistory struct {
	height int32
	header wire.BlockHeader
	nodes  map[int32]*sparseHistory
}

func (n *sparseHistory) Height() int32    { return n.height }
func (n *sparseHistory) Bits() uint32     { return n.header.Bits }
func (n *sparseHistory) Timestamp() int64 { return n.header.Timestamp.Unix() }
func (n *sparseHistory) Parent() blockchain.HeaderCtx {
	return n.RelativeAncestorCtx(1)
}
func (n *sparseHistory) RelativeAncestorCtx(distance int32) blockchain.HeaderCtx {
	if distance < 0 {
		return nil
	}
	p := n.nodes[n.height-distance]
	if p == nil {
		return nil
	}
	return p
}

func realRetargetHeaders(t *testing.T) map[int32]*sparseHistory {
	t.Helper()
	nodes := make(map[int32]*sparseHistory)
	heights := []int32{30240}
	for h := int32(32245); h <= 32256; h++ {
		heights = append(heights, h)
	}
	for _, h := range heights {
		raw, err := os.ReadFile(filepath.Join("testdata", "mainnet-retarget", fmt.Sprintf("%d.hex", h)))
		if err != nil {
			t.Fatal(err)
		}
		encoded := strings.TrimSpace(string(raw))
		if len(encoded) != 160 {
			t.Fatalf("height %d: want exactly 80 header bytes", h)
		}
		data, err := hex.DecodeString(encoded)
		if err != nil {
			t.Fatal(err)
		}
		var header wire.BlockHeader
		if err := header.Deserialize(bytes.NewReader(data)); err != nil {
			t.Fatal(err)
		}
		nodes[h] = &sparseHistory{height: h, header: header, nodes: nodes}
	}
	// These literal anchors are independent of the decoder/checker under test.
	for h, want := range map[int32]string{
		30240: "000000000fa8bfa0f0dd32f956b874b2c7f1772c5fbedcb1b35e03335c7fb0a8",
		32256: "000000004f2886a170adb7204cb0c7a824217dd24d11a74423d564c4e0904967",
	} {
		if got := nodes[h].header.BlockHash().String(); got != want {
			t.Fatalf("height %d: hash %s", h, got)
		}
	}
	for h := int32(32246); h <= 32256; h++ {
		if nodes[h].header.PrevBlock != nodes[h-1].header.BlockHash() {
			t.Fatalf("broken parent at %d", h)
		}
	}
	return nodes
}

func TestHistoricalDifficultyChange(t *testing.T) {
	nodes := realRetargetHeaders(t)
	for h, n := range nodes {
		if err := blockchain.CheckBlockHeaderSanity(&n.header, mainnetContext{}.ChainParams().PowLimit,
			fixedTimeSource{time.Unix(1262153464, 0)}, blockchain.BFNone); err != nil {
			t.Fatalf("PoW/sanity at %d: %v", h, err)
		}
	}
	previous, current := nodes[32255], nodes[32256]
	if nodes[30240].Bits() != 0x1d00ffff || previous.Bits() != 0x1d00ffff || current.Bits() != 0x1d00d86a {
		t.Fatal("unexpected historical difficulty values")
	}
	if previous.Timestamp()-nodes[30240].Timestamp() != 1022578 {
		t.Fatal("unexpected epoch elapsed time")
	}
	if err := blockchain.CheckBlockHeaderContext(&current.header, previous, blockchain.BFNone, mainnetContext{}, true); err != nil {
		t.Fatal(err)
	}
	bad := current.header
	bad.Bits = previous.Bits()
	assertRule(t, blockchain.CheckBlockHeaderContext(&bad, previous, blockchain.BFNone, mainnetContext{}, true), blockchain.ErrUnexpectedDifficulty)
	bad = current.header
	bad.Timestamp = blockchain.CalcPastMedianTime(previous)
	assertRule(t, blockchain.CheckBlockHeaderContext(&bad, previous, blockchain.BFNone, mainnetContext{}, true), blockchain.ErrTimeTooOld)
	if blockchain.CalcWork(current.Bits()).Cmp(blockchain.CalcWork(previous.Bits())) <= 0 {
		t.Fatal("increased difficulty must increase per-header work")
	}
	if previous.RelativeAncestorCtx(100) != nil {
		t.Fatal("missing ancestry must not be fabricated")
	}
}
