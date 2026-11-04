package p2psource

import (
	"bytes"
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
)

type fakeBackend struct {
	closes   atomic.Int32
	entered  chan struct{}
	wait     bool
	raw      []byte
	startErr error
}

func (f *fakeBackend) Start(context.Context) error { return f.startErr }
func (f *fakeBackend) Status(context.Context) (Status, error) {
	return Status{Genesis: *chaincfg.RegressionNetParams.GenesisHash}, nil
}
func (f *fakeBackend) Hash(context.Context, int64) (chainhash.Hash, error) {
	return *chaincfg.RegressionNetParams.GenesisHash, nil
}
func (f *fakeBackend) Block(ctx context.Context, _ chainhash.Hash) ([]byte, error) {
	if f.wait {
		if f.entered != nil {
			close(f.entered)
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return bytes.Clone(f.raw), nil
}
func (f *fakeBackend) Close() error { f.closes.Add(1); return nil }

func TestInProcessCancelCloseAndSingleFlight(t *testing.T) {
	var uninitialized Source
	if err := uninitialized.Close(); !errors.Is(err, ErrClosed) {
		t.Fatal("uninitialized source accepted", err)
	}
	f := &fakeBackend{wait: true, entered: make(chan struct{})}
	s, err := New(context.Background(), f, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.Block(context.Background(), *chaincfg.RegressionNetParams.GenesisHash)
		done <- err
	}()
	<-f.entered
	if _, err := s.Hash(context.Background(), 0); !errors.Is(err, ErrBusy) {
		t.Fatal("unbounded request queue", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("owned call leaked")
	}
	if err := s.Close(); err != nil || f.closes.Load() != 1 {
		t.Fatal("duplicate backend close", err, f.closes.Load())
	}
	if _, err := s.Hash(context.Background(), 0); !errors.Is(err, ErrClosed) {
		t.Fatal("closed source reused", err)
	}
}

func TestNodeContextAndDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	f := &fakeBackend{wait: true}
	limits := DefaultLimits()
	limits.RequestTimeout = 10 * time.Millisecond
	s, err := New(ctx, f, limits)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Block(context.Background(), *chaincfg.RegressionNetParams.GenesisHash); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	cancel()
	if _, err := s.Hash(context.Background(), 0); !errors.Is(err, context.Canceled) {
		t.Fatal("node context ignored", err)
	}
}

func TestBlockValidationAndFailedStart(t *testing.T) {
	f := &fakeBackend{startErr: errors.New("unready")}
	if s, err := New(context.Background(), f, DefaultLimits()); err == nil || s != nil || f.closes.Load() != 1 {
		t.Fatal("partial start leaked")
	}
	for _, raw := range [][]byte{{1}, make([]byte, 4_000_001)} {
		s, err := New(context.Background(), &fakeBackend{raw: raw}, DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Block(context.Background(), *chaincfg.RegressionNetParams.GenesisHash); err == nil {
			t.Fatal("invalid block accepted")
		}
		s.Close()
	}
}

func TestCompleteBlockPortAndHistoricalContext(t *testing.T) {
	var raw bytes.Buffer
	if err := chaincfg.RegressionNetParams.GenesisBlock.Serialize(&raw); err != nil {
		t.Fatal(err)
	}
	f := &fakeBackend{raw: raw.Bytes()}
	s, err := New(context.Background(), f, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	hash := *chaincfg.RegressionNetParams.GenesisHash
	got, err := s.Block(context.Background(), hash)
	if err != nil || !bytes.Equal(got, raw.Bytes()) {
		t.Fatal("complete block port", err)
	}
	got[0] ^= 0xff
	if f.raw[0] != raw.Bytes()[0] {
		t.Fatal("backend buffer alias exposed")
	}
	id := chaincfg.RegressionNetParams.GenesisBlock.Transactions[0].TxHash()
	loc, err := s.LocateBefore(context.Background(), id, 1, 0)
	if err != nil || loc.Height != 0 || loc.BlockHash != hash {
		t.Fatal("complete prefix port", loc, err)
	}
}
