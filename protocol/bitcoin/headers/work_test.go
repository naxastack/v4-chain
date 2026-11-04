package headers

import (
	"errors"
	"testing"
	"time"

	"github.com/btcsuite/btcd/blockchain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
)

func minedAt(parent wire.BlockHeader, seconds int64, bits uint32, salt byte) wire.BlockHeader {
	h := wire.BlockHeader{Version: 4, PrevBlock: parent.BlockHash(), Timestamp: parent.Timestamp.Add(time.Duration(seconds) * time.Second), Bits: bits}
	h.MerkleRoot[0] = salt
	for {
		hash := h.BlockHash()
		if blockchain.HashToBig(&hash).Cmp(blockchain.CompactToBig(bits)) <= 0 {
			return h
		}
		h.Nonce++
	}
}
func TestShorterHigherWorkForkUsingRealPoWAndRetarget(t *testing.T) {
	// A short, test-only retarget interval makes real PoW forks inexpensive.
	// No cumulative-work value is fabricated and this is not a public network.
	c := fresh(t)
	p := chaincfg.RegressionNetParams
	p.PoWNoRetargeting = false
	p.ReduceMinDifficulty = false
	p.TargetTimePerBlock = time.Minute
	p.TargetTimespan = 4 * time.Minute
	c.params = &p
	g := p.GenesisBlock.Header
	a := g
	var long [][]byte
	for i := 0; i < 6; i++ {
		a = minedAt(a, 80, 0x207fffff, byte(i))
		long = append(long, raw(a))
	}
	if _, e := c.Submit(long, testNow); e != nil {
		t.Fatal(e)
	}
	b := g
	var short [][]byte
	for i := 0; i < 4; i++ {
		bits := uint32(0x207fffff)
		if i == 3 {
			bits = 0x201fffff
		}
		b = minedAt(b, 1, bits, byte(i+40))
		short = append(short, raw(b))
	}
	r, e := c.Submit(short, testNow)
	if e != nil {
		t.Fatal(e)
	}
	if c.Tip().Height != 4 || c.Tip().Hash != b.BlockHash() || len(r.Removed) != 6 || len(r.Added) != 4 {
		t.Fatal("selected by height instead of work")
	}
	if n, e := c.Confirmations(g.BlockHash()); e != nil || n != 5 {
		t.Fatalf("confirmation rollback %d %v", n, e)
	}
}
func TestReadBudgetFailureIsInertAndRetryable(t *testing.T) {
	s := openDisk(t, t.TempDir())
	if _, e := Open(testConfig(), s, testNow); e != nil {
		t.Fatal(e)
	}
	c, e := OpenTrusted(testConfig(), s, testNow)
	if e != nil {
		t.Fatal(e)
	}
	before := c.Tip()
	c.reads = 4096
	next := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	if _, e = c.Submit([][]byte{raw(next)}, testNow); !errors.Is(e, ErrContextBudget) {
		t.Fatal(e)
	}
	if !c.Ready() || c.Tip() != before {
		t.Fatal("unverified budget request paused chain")
	}
}

func TestTransitionBudgetIncludesLastAncestorStep(t *testing.T) {
	for _, online := range []bool{false, true} {
		t.Run(map[bool]string{false: "full", true: "online"}[online], func(t *testing.T) {
			cfg := testConfig()
			cfg.MaxBatch, cfg.MaxRollback = 3, 3
			disk := openDisk(t, t.TempDir())
			c, err := Open(cfg, disk, testNow)
			if err != nil {
				t.Fatal(err)
			}
			g := chaincfg.RegressionNetParams.GenesisBlock.Header
			a1 := mine(g, 31)
			a2 := mine(a1, 32)
			b1 := mine(g, 41)
			b2 := mine(b1, 42)
			b3 := mine(b2, 43)
			submit(t, c, a1, a2)
			submit(t, c, b1, b2, b3)
			if online {
				c, err = OpenTrusted(cfg, disk, testNow)
				if err != nil {
					t.Fatal(err)
				}
			}
			before := c.Tip()
			a3 := mine(a2, 33)
			a4 := mine(a3, 34)
			// Three removed plus four added exceeds the six-step budget by
			// exactly the final common-ancestor step. All headers are valid.
			if _, err = c.Submit([][]byte{raw(a3), raw(a4)}, testNow); !errors.Is(err, ErrRecoveryRequired) {
				t.Fatalf("seven-step transition escaped six-step budget: %v", err)
			}
			if c.Tip() != before || c.Ready() {
				t.Fatal("over-budget transition changed tip or stayed ready")
			}
			if reopened, err := OpenExisting(cfg, disk, testNow); err != nil || reopened.Ready() || reopened.Tip() != before {
				t.Fatal("transition recovery evidence did not survive audit", err)
			}
		})
	}
}
