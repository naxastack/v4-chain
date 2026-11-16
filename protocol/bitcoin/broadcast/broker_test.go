package broadcast

import (
	"context"
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"runtime"
	"testing"
	"time"
)

func readBroker(t *testing.T, b *Broker, height int64, commit [32]byte, view View) (View, error) {
	t.Helper()
	ch := make(chan response, 1)
	go func() { v, e := b.ReadCommitted(context.Background(), Query{}); ch <- response{v, e} }()
	end := time.Now().Add(time.Second)
	for b.Pending() == 0 && time.Now().Before(end) {
		runtime.Gosched()
	}
	if b.Drain(height, commit, func(Query) (View, error) { return view, nil }) != 1 {
		t.Fatal("request not drained")
	}
	out := <-ch
	return out.view, out.err
}
func TestBroadcastBrokerCommittedView(t *testing.T) {
	b := NewBroker("test", [32]byte{1}, [32]byte{2})
	defer b.Close()
	input := View{ChainID: "test", NaxaGenesis: [32]byte{1}, BitcoinGenesis: [32]byte{2}, Signed: &redemption.SignedWithdrawal{SignedTx: []byte{1}}}
	got, e := readBroker(t, b, 2, [32]byte{3}, input)
	if e != nil {
		t.Fatal(e)
	}
	input.Signed.SignedTx[0] = 9
	if got.Signed.SignedTx[0] != 1 {
		t.Fatal("view aliased")
	}
	if _, e = readBroker(t, b, 1, [32]byte{4}, input); !errors.Is(e, ErrUnavailable) {
		t.Fatal("rollback accepted", e)
	}
	if _, e = readBroker(t, b, 2, [32]byte{4}, input); !errors.Is(e, ErrUnavailable) {
		t.Fatal("same-height fork accepted", e)
	}
	input.BitcoinGenesis = [32]byte{99}
	if _, e = readBroker(t, b, 3, [32]byte{5}, input); !errors.Is(e, ErrUnavailable) {
		t.Fatal("wrong domain", e)
	}
}
func TestBroadcastBrokerBoundsAndClose(t *testing.T) {
	b := NewBroker("test", [32]byte{1}, [32]byte{2})
	if _, e := b.ReadCommitted(context.Background(), Query{Limit: 9}); e == nil {
		t.Fatal("unbounded page")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	if _, e := b.ReadCommitted(ctx, Query{}); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal(e)
	}
	b.Close()
	if _, e := b.ReadCommitted(context.Background(), Query{}); !errors.Is(e, ErrUnavailable) {
		t.Fatal(e)
	}
}
