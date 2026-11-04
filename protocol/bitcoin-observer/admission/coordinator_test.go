package admission

import (
	"context"
	"errors"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/admission"
	"testing"
)

type fakeSource struct{ fail bool }

func (s *fakeSource) Status(context.Context) (p2psource.Status, error) {
	return p2psource.Status{Ready: !s.fail}, nil
}
func (s *fakeSource) Hash(context.Context, int64) (chainhash.Hash, error) {
	return chainhash.Hash{}, nil
}
func (s *fakeSource) Block(context.Context, chainhash.Hash) ([]byte, error) {
	return nil, errors.New("unexpected download")
}
func TestCoordinatorLifecycleAndQueue(t *testing.T) {
	c := New(true)
	c.Start()
	view := core.AcceptedView{ChainID: "test"}
	if err := c.Warm(view, nil); err != nil {
		t.Fatal(err)
	}
	src := &fakeSource{}
	if err := c.Refresh(context.Background(), src); err != nil {
		t.Fatal(err)
	}
	snap, life := c.Load()
	if snap == nil || !life.Running {
		t.Fatal("not published")
	}
	src.fail = true
	if c.Refresh(context.Background(), src) == nil {
		t.Fatal("not ready accepted")
	}
	snap, _ = c.Load()
	if snap != nil {
		t.Fatal("fault retained qualification")
	}
	ns := make([]core.Need, 129)
	if c.Warm(view, ns) != ErrQueueFull {
		t.Fatal("unbounded demand")
	}
	c.Close()
	if c.Refresh(context.Background(), src) == nil {
		t.Fatal("closed refresh")
	}
}
