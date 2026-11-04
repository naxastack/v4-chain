package headers

import (
	"bytes"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
)

func mine(parent wire.BlockHeader, salt uint32) wire.BlockHeader {
	h := wire.BlockHeader{Version: 4, PrevBlock: parent.BlockHash(), Bits: parent.Bits,
		Timestamp: parent.Timestamp.Add(time.Minute), Nonce: salt}
	h.MerkleRoot[0] = byte(salt)
	for {
		hash := h.BlockHash()
		if blockchain.HashToBig(&hash).Cmp(blockchain.CompactToBig(h.Bits)) <= 0 {
			return h
		}
		h.Nonce++
	}
}
func raw(h wire.BlockHeader) []byte { var b bytes.Buffer; _ = h.Serialize(&b); return b.Bytes() }
func fresh(t *testing.T) *Chain {
	t.Helper()
	c, err := New(Config{Network: "regtest", MaxBatch: 128, MaxRecords: 100000, MaxRollback: 128})
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func submit(t *testing.T, c *Chain, hs ...wire.BlockHeader) Transition {
	t.Helper()
	input := make([][]byte, len(hs))
	for i, h := range hs {
		input[i] = raw(h)
	}
	r, err := c.Submit(input, time.Unix(2000000000, 0))
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func TestAtomicBatchAndDuplicate(t *testing.T) {
	c := fresh(t)
	g := chaincfg.RegressionNetParams.GenesisBlock.Header
	a := mine(g, 1)
	b := mine(a, 2)
	_, err := c.Submit([][]byte{raw(a), raw(b)[:79]}, time.Unix(2000000000, 0))
	if err == nil {
		t.Fatal("accepted truncated header")
	}
	if c.Tip().Height != 0 {
		t.Fatal("partial batch persisted")
	}
	r := submit(t, c, a, b)
	if len(r.Added) != 2 || c.Tip().Height != 2 {
		t.Fatal("wrong extension")
	}
	before := c.Tip()
	submit(t, c, a, b)
	if c.Tip() != before {
		t.Fatal("duplicate refreshed tip/version/time")
	}
}
func TestForkTieAndConfirmations(t *testing.T) {
	c := fresh(t)
	g := chaincfg.RegressionNetParams.GenesisBlock.Header
	a := mine(g, 1)
	aa := mine(a, 2)
	b := mine(g, 3)
	bb := mine(b, 4)
	bbb := mine(bb, 5)
	submit(t, c, a, aa)
	before := c.Tip()
	submit(t, c, b, bb)
	if c.Tip() != before {
		t.Fatal("equal-work fork selected")
	}
	r := submit(t, c, b, bb, bbb)
	if len(r.Removed) != 2 || len(r.Added) != 3 || c.Tip().Hash != bbb.BlockHash() {
		t.Fatal("wrong reorg")
	}
	if _, err := c.Confirmations(a.BlockHash()); !errors.Is(err, ErrNotCanonical) {
		t.Fatalf("orphan: %v", err)
	}
	if n, err := c.Confirmations(b.BlockHash()); err != nil || n != 3 {
		t.Fatalf("confirmations %d %v", n, err)
	}
}
func TestInvalidAndFutureDoNotPause(t *testing.T) {
	for _, kind := range []string{"unknown", "future", "mtp", "pow", "size"} {
		t.Run(kind, func(t *testing.T) {
			c := fresh(t)
			g := chaincfg.RegressionNetParams.GenesisBlock.Header
			h := mine(g, 1)
			now := time.Unix(2000000000, 0)
			switch kind {
			case "unknown":
				h.PrevBlock[0] ^= 1
			case "future":
				now = h.Timestamp.Add(-2*time.Hour - time.Second)
			case "mtp":
				h.Timestamp = g.Timestamp
			case "pow":
				h.Bits = 0
			case "size":
			}
			input := raw(h)
			if kind == "size" {
				input = append(input, 0)
			}
			if _, err := c.Submit([][]byte{input}, now); err == nil {
				t.Fatal("accepted invalid input")
			}
			if !c.Ready() || c.Tip().Height != 0 {
				t.Fatal("invalid caller changed readiness/tip")
			}
		})
	}
}
func TestVerifiedBudgetBreachFailsClosed(t *testing.T) {
	c, err := New(Config{Network: "regtest", MaxBatch: 128, MaxRecords: 100000, MaxRollback: 1})
	if err != nil {
		t.Fatal(err)
	}
	g := chaincfg.RegressionNetParams.GenesisBlock.Header
	a := mine(g, 1)
	aa := mine(a, 2)
	b := mine(g, 3)
	bb := mine(b, 4)
	bbb := mine(bb, 5)
	submit(t, c, a, aa)
	old := c.Tip()
	_, err = c.Submit([][]byte{raw(b), raw(bb), raw(bbb)}, time.Unix(2000000000, 0))
	if !errors.Is(err, ErrRecoveryRequired) || c.Ready() || c.Tip() != old {
		t.Fatalf("budget state: %v", err)
	}
	if _, err = c.Confirmations(a.BlockHash()); !errors.Is(err, ErrRecoveryRequired) {
		t.Fatal("recovery allowed confirmations")
	}
}
func TestConfigAndConsensusTime(t *testing.T) {
	if _, err := New(Config{Network: "other", MaxBatch: 128, MaxRecords: 100, MaxRollback: 1}); err == nil {
		t.Fatal("unknown network")
	}
	c := fresh(t)
	g := chaincfg.RegressionNetParams.GenesisBlock.Header
	a := mine(g, 1)
	if _, err := c.Submit([][]byte{raw(a)}, a.Timestamp.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
}

func TestRuleErrorsAndWholeBatchRollback(t *testing.T) {
	for _, tc := range []struct {
		name string
		code blockchain.ErrorCode
	}{
		{"mtp", blockchain.ErrTimeTooOld},
		{"difficulty", blockchain.ErrUnexpectedDifficulty},
		{"future", blockchain.ErrTimeTooNew},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fresh(t)
			g := chaincfg.RegressionNetParams.GenesisBlock.Header
			a := mine(g, 1)
			b := mine(a, 2)
			now := time.Unix(2000000000, 0)
			switch tc.name {
			case "mtp":
				b.Timestamp = g.Timestamp
			case "difficulty":
				b.Bits = 0x207ffffe
			case "future":
				now = b.Timestamp.Add(-2*time.Hour - time.Second)
			}
			for {
				hash := b.BlockHash()
				if blockchain.HashToBig(&hash).Cmp(blockchain.CompactToBig(b.Bits)) <= 0 {
					break
				}
				b.Nonce++
			}
			_, err := c.Submit([][]byte{raw(a), raw(b)}, now)
			var rule blockchain.RuleError
			if !errors.As(err, &rule) || rule.ErrorCode != tc.code {
				t.Fatalf("got %v, want %v", err, tc.code)
			}
			if c.Tip().Height != 0 || !c.Ready() {
				t.Fatal("failed batch changed state")
			}
		})
	}
}
func TestResourceCapsAndRecoveryIsSticky(t *testing.T) {
	c, err := New(Config{Network: "regtest", MaxBatch: 1, MaxRecords: 2, MaxRollback: 1})
	if err != nil {
		t.Fatal(err)
	}
	g := chaincfg.RegressionNetParams.GenesisBlock.Header
	a := mine(g, 1)
	b := mine(a, 2)
	if _, err = c.Submit([][]byte{raw(a), raw(b)}, time.Unix(2000000000, 0)); err == nil || !c.Ready() {
		t.Fatal("oversize batch did not reject inertly")
	}
	submit(t, c, a)
	old := c.Tip()
	if _, err = c.Submit([][]byte{raw(b)}, time.Unix(2000000000, 0)); !errors.Is(err, ErrRecoveryRequired) {
		t.Fatal(err)
	}
	if _, err = c.Submit([][]byte{raw(a)}, time.Unix(2000000000, 0)); !errors.Is(err, ErrRecoveryRequired) || c.Tip() != old {
		t.Fatal("ordinary submit cleared recovery")
	}
}
func TestConcurrentDuplicateSubmission(t *testing.T) {
	c := fresh(t)
	a := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := c.Submit([][]byte{raw(a)}, time.Unix(2000000000, 0))
			_ = c.Tip()
			_ = c.Ready()
			_, _ = c.Confirmations(a.BlockHash())
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if c.Tip().Height != 1 || c.Tip().Revision != 1 {
		t.Fatal("duplicate concurrent writes")
	}
}
