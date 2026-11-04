package headers

import (
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

func TestOpenExistingNeverInitializes(t *testing.T) {
	s := openDisk(t, t.TempDir())
	if _, e := OpenExisting(testConfig(), s, testNow); e == nil {
		t.Fatal("initialized missing state")
	}
	if e := s.View(func(r kv.Reader) error {
		b, e := r.Get(metaKey)
		if b != nil {
			t.Fatal("query created metadata")
		}
		return e
	}); e != nil {
		t.Fatal(e)
	}
	if _, e := Open(testConfig(), s, testNow); e != nil {
		t.Fatal(e)
	}
	if _, e := OpenExisting(testConfig(), s, testNow); e != nil {
		t.Fatal(e)
	}
}
