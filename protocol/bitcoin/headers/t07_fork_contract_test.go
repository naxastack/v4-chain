package headers

import (
	"errors"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
)

// A non-winning side header is not a durable staging entry. Relayers must
// submit the connected winning branch in a single bounded batch.
func TestT07CompleteForkBatchContract(t *testing.T) {
	s := openDisk(t, t.TempDir())
	c, e := Open(testConfig(), s, testNow)
	if e != nil {
		t.Fatal(e)
	}
	g := chaincfg.RegressionNetParams.GenesisBlock.Header
	a := mine(g, 1)
	aa := mine(a, 2)
	submit(t, c, a, aa)
	b := mine(g, 11)
	bb := mine(b, 12)
	bbb := mine(bb, 13)
	if _, e = c.Submit([][]byte{raw(b)}, testNow); e != nil {
		t.Fatal(e)
	}
	c, e = OpenExisting(testConfig(), s, testNow)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.Submit([][]byte{raw(bb)}, testNow); !errors.Is(e, ErrUnknownParent) {
		t.Fatal("side header unexpectedly persisted", e)
	}
	if c.Tip().Hash != aa.BlockHash() {
		t.Fatal("failed partial fork changed tip")
	}
	transition, e := c.Submit([][]byte{raw(b), raw(bb), raw(bbb)}, testNow)
	if e != nil || len(transition.Removed) != 2 || len(transition.Added) != 3 || c.Tip().Hash != bbb.BlockHash() {
		t.Fatalf("bad complete fork transition %+v %v", transition, e)
	}
}
