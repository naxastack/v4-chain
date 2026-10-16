package btcprimitivesvalidation

import (
	"errors"
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
)

// These immutable fixtures adapt public btcd interfaces, not its retarget code.
type headerNode struct {
	height int32
	header wire.BlockHeader
	parent *headerNode
}

func (n *headerNode) Height() int32    { return n.height }
func (n *headerNode) Bits() uint32     { return n.header.Bits }
func (n *headerNode) Timestamp() int64 { return n.header.Timestamp.Unix() }
func (n *headerNode) Parent() blockchain.HeaderCtx {
	if n.parent == nil {
		return nil
	}
	return n.parent
}
func (n *headerNode) RelativeAncestorCtx(distance int32) blockchain.HeaderCtx {
	for distance > 0 && n != nil {
		n = n.parent
		distance--
	}
	if n == nil {
		return nil
	}
	return n
}

type mainnetContext struct{}

func (mainnetContext) ChainParams() *chaincfg.Params { return &chaincfg.MainNetParams }
func (mainnetContext) BlocksPerRetarget() int32      { return 2016 }
func (mainnetContext) MinRetargetTimespan() int64    { return 302400 }
func (mainnetContext) MaxRetargetTimespan() int64    { return 4838400 }
func (mainnetContext) VerifyCheckpoint(int32, *chainhash.Hash) bool {
	panic("checkpoint policy is outside this context fixture")
}
func (mainnetContext) FindPreviousCheckpoint() (blockchain.HeaderCtx, error) {
	panic("checkpoint policy is outside this context fixture")
}

func epochNodes(span int64, bits uint32) *headerNode {
	var tip *headerNode
	for height := int32(0); height < 2016; height++ {
		tip = &headerNode{
			height: height, parent: tip,
			header: wire.BlockHeader{Version: 4, Bits: bits,
				Timestamp: time.Unix(1230000000+span*int64(height)/2015, 0)},
		}
	}
	return tip
}

func assertRule(t *testing.T, err error, want blockchain.ErrorCode) {
	t.Helper()
	var rule blockchain.RuleError
	if !errors.As(err, &rule) || rule.ErrorCode != want {
		t.Fatalf("got %v; want rule %v", err, want)
	}
}

func TestRetargetContextAPI(t *testing.T) {
	// Literal compact targets are independently specified; expected values are
	// not obtained by calling the same retarget implementation under test.
	cases := []struct {
		name string
		span int64
		old  uint32
		want uint32
	}{
		{"unchanged", 1209600, 0x1c0ffff0, 0x1c0ffff0},
		{"half-timespan", 604800, 0x1c0ffff0, 0x1c07fff8},
		{"double-timespan", 2419200, 0x1c0ffff0, 0x1c1fffe0},
		{"minimum-clamp", 1, 0x1c0ffff0, 0x1c03fffc},
		{"maximum-clamp", 10000000, 0x1c0ffff0, 0x1c3fffc0},
		{"pow-limit-cap", 4838400, 0x1d00ffff, 0x1d00ffff},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tip := epochNodes(tc.span, tc.old)
			header := wire.BlockHeader{Version: 4, Bits: tc.want, Timestamp: tip.header.Timestamp.Add(600 * time.Second)}
			// Only hard-coded btcd checkpoints are skipped. BFNone retains
			// contextual difficulty and MTP checks. This call does not check PoW.
			if err := blockchain.CheckBlockHeaderContext(&header, tip, blockchain.BFNone, mainnetContext{}, true); err != nil {
				t.Fatal(err)
			}
			header.Bits = tc.want - 1
			assertRule(t, blockchain.CheckBlockHeaderContext(&header, tip, blockchain.BFNone, mainnetContext{}, true), blockchain.ErrUnexpectedDifficulty)
		})
	}
}

func TestHistoricalHeaderContextAPI(t *testing.T) {
	blocks := historicalBlocks(t)
	tip := &headerNode{header: blocks[0].MsgBlock().Header}
	for height := 1; height < len(blocks); height++ {
		header := blocks[height].MsgBlock().Header
		if err := blockchain.CheckBlockHeaderContext(&header, tip, blockchain.BFNone, mainnetContext{}, true); err != nil {
			t.Fatalf("context at height %d: %v", height, err)
		}
		tip = &headerNode{height: int32(height), header: header, parent: tip}
	}
	bad := wire.BlockHeader{Version: 4, Bits: tip.Bits(), Timestamp: blockchain.CalcPastMedianTime(tip)}
	assertRule(t, blockchain.CheckBlockHeaderContext(&bad, tip, blockchain.BFNone, mainnetContext{}, true), blockchain.ErrTimeTooOld)
	bad.Timestamp = bad.Timestamp.Add(time.Second)
	if err := blockchain.CheckBlockHeaderContext(&bad, tip, blockchain.BFNone, mainnetContext{}, true); err != nil {
		t.Fatalf("timestamp after MTP: %v", err)
	}
	bad.Bits--
	assertRule(t, blockchain.CheckBlockHeaderContext(&bad, tip, blockchain.BFNone, mainnetContext{}, true), blockchain.ErrUnexpectedDifficulty)
}

type fixedTimeSource struct{ now time.Time }

func TestHeaderContextMissingHistoryAndVersions(t *testing.T) {
	t.Run("missing-retarget-ancestor", func(t *testing.T) {
		tip := &headerNode{height: 2015, header: wire.BlockHeader{Bits: 0x1c0ffff0, Timestamp: time.Unix(1230000000, 0)}}
		header := wire.BlockHeader{Version: 4, Bits: tip.Bits(), Timestamp: tip.header.Timestamp.Add(time.Hour)}
		err := blockchain.CheckBlockHeaderContext(&header, tip, blockchain.BFNone, mainnetContext{}, true)
		var assertion blockchain.AssertError
		if !errors.As(err, &assertion) {
			t.Fatalf("missing history: got %v; want AssertError", err)
		}
	})
	for _, tc := range []struct {
		name    string
		height  int32
		version int32
	}{
		{"bip34", 227931, 1},
		{"bip66", 363725, 2},
		{"bip65", 388381, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tip := &headerNode{height: tc.height - 1, header: wire.BlockHeader{Bits: 0x1c0ffff0, Timestamp: time.Unix(1230000000, 0)}}
			header := wire.BlockHeader{Version: tc.version, Bits: tip.Bits(), Timestamp: tip.header.Timestamp.Add(time.Hour)}
			assertRule(t, blockchain.CheckBlockHeaderContext(&header, tip, blockchain.BFNone, mainnetContext{}, true), blockchain.ErrBlockVersionTooOld)
		})
	}
}

func (s fixedTimeSource) AdjustedTime() time.Time       { return s.now }
func (fixedTimeSource) AddTimeSample(string, time.Time) {}
func (fixedTimeSource) Offset() time.Duration           { return 0 }

func TestDeterministicHeaderTimeSource(t *testing.T) {
	header := chaincfg.MainNetParams.GenesisBlock.Header
	check := func(now time.Time) error {
		return blockchain.CheckBlockHeaderSanity(&header, chaincfg.MainNetParams.PowLimit, fixedTimeSource{now}, blockchain.BFNone)
	}
	if err := check(header.Timestamp.Add(-2 * time.Hour)); err != nil {
		t.Fatalf("exact future-time boundary: %v", err)
	}
	assertRule(t, check(header.Timestamp.Add(-2*time.Hour-time.Second)), blockchain.ErrTimeTooNew)
	header.Timestamp = header.Timestamp.Add(time.Nanosecond)
	assertRule(t, check(header.Timestamp.Add(time.Hour)), blockchain.ErrInvalidTime)
}
