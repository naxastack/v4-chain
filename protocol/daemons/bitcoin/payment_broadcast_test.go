package bitcoin

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
)

type scriptedBroadcast struct{ err error }

type waitingBroadcast struct{ calls int }

func (b *waitingBroadcast) Submit(ctx context.Context, _ []byte) (chainhash.Hash, error) {
	b.calls++
	<-ctx.Done()
	return chainhash.Hash{}, ctx.Err()
}
func TestBroadcastRealDeadlineAndDisabledNeverCalls(t *testing.T) {
	b := &waitingBroadcast{}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	result := RunPaymentBroadcast(ctx, true, [][]byte{{1}}, b)
	if b.calls != 1 || len(result) != 1 || result[0].Class != "timeout" || result[0].Attempts != 1 {
		t.Fatal(b.calls, result)
	}
	result = RunPaymentBroadcast(context.Background(), false, [][]byte{{1}}, b)
	if b.calls != 1 || result[0].Attempts != 0 || result[0].Class != "closed" {
		t.Fatal("disabled relay called backend", b.calls, result)
	}
}

func (s scriptedBroadcast) Submit(context.Context, []byte) (chainhash.Hash, error) {
	if s.err != nil {
		return chainhash.Hash{}, s.err
	}
	return chainhash.Hash{7}, nil
}
func TestBroadcastHasNoChainEffect(t *testing.T) {
	raw := [][]byte{{1, 2, 3}}
	if got := RunPaymentBroadcast(context.Background(), false, raw, scriptedBroadcast{}); len(got) != 1 || got[0].Class != "closed" || got[0].TxID != (chainhash.Hash{}) {
		t.Fatal(got)
	}
	if got := RunPaymentBroadcast(context.Background(), true, raw, nil); len(got) != 1 || got[0].Class != "closed" {
		t.Fatal(got)
	}
	if got := RunPaymentBroadcast(context.Background(), true, raw, scriptedBroadcast{}); got[0].Class != "submitted" || got[0].TxID[0] != 7 {
		t.Fatal(got)
	}
	if got := RunPaymentBroadcast(context.Background(), true, raw, scriptedBroadcast{err: errors.New("transaction already in mempool")}); got[0].Class != "exists" {
		t.Fatal(got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()
	time.Sleep(2 * time.Millisecond)
	if got := RunPaymentBroadcast(ctx, true, raw, scriptedBroadcast{err: context.DeadlineExceeded}); got[0].Class != "timeout" {
		t.Fatal(got)
	}
}
