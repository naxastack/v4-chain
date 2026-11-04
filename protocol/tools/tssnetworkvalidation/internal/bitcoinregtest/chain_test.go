package bitcoinregtest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/btcsuite/btcd/wire"
)

type broadcastRPC struct {
	tx     *wire.MsgTx
	calls  int
	bad    bool
	cancel context.CancelFunc
	wrong  bool
}

func (f *broadcastRPC) Call(ctx context.Context, m string, args []string, out any) error {
	f.calls++
	if m == "sendrawtransaction" {
		if f.cancel != nil {
			f.cancel()
		}
		if f.wrong {
			*out.(*string) = "wrong"
			return nil
		}
		return ErrCoreRPC
	}
	if m == "getrawtransaction" {
		if f.bad {
			return ErrCoreRPC
		}
		raw, e := serialize(f.tx)
		if e != nil {
			return e
		}
		*out.(*string) = raw
		return nil
	}
	return ErrCoreRPC
}
func TestUnknownBroadcastQueriesOriginalTransaction(t *testing.T) {
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{}, nil, nil))
	tx.AddTxOut(wire.NewTxOut(1000, []byte{0x51}))
	f := &broadcastRPC{tx: tx}
	id, recovered, e := BroadcastExact(context.Background(), f, tx)
	if e != nil || !recovered || id != tx.TxHash().String() || f.calls != 2 {
		t.Fatal("lost response not recovered by exact query", e)
	}
	f = &broadcastRPC{tx: tx, bad: true}
	if _, _, e = BroadcastExact(context.Background(), f, tx); e == nil || f.calls != 2 {
		t.Fatal("unknown payment called complete")
	}
	f = &broadcastRPC{tx: tx, wrong: true}
	if _, _, e = BroadcastExact(context.Background(), f, tx); e == nil {
		t.Fatal("wrong txid accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	f = &broadcastRPC{tx: tx, cancel: cancel}
	if _, _, e = BroadcastExact(ctx, f, tx); !errors.Is(e, context.Canceled) || f.calls != 1 {
		t.Fatal("cancelled broadcast retried", e)
	}
}

func TestObservedDataBudgetWithoutFillingDisk(t *testing.T) {
	dir := t.TempDir()
	f, e := os.Create(filepath.Join(dir, "sparse-test"))
	if e != nil {
		t.Fatal(e)
	}
	// A sparse logical-size fixture allocates no two-GiB data payload.
	if e = f.Truncate(MaxCoreBytes + 1); e != nil {
		f.Close()
		t.Fatal(e)
	}
	f.Close()
	if _, e = CheckBudget(dir); !errors.Is(e, ErrResourceBudget) {
		t.Fatal("observed limit not enforced", e)
	}
}
