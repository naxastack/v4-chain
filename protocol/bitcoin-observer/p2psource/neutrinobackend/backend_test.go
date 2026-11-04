package neutrinobackend

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource"
)

var New = p2psource.New
var DefaultLimits = p2psource.DefaultLimits

func TestNeutrinoConfiguration(t *testing.T) {
	for _, cfg := range []NeutrinoConfig{
		{}, {StateDir: t.TempDir()},
		{StateDir: t.TempDir(), Peers: []string{"example.com:8333"}},
		{StateDir: t.TempDir(), Peers: []string{"127.0.0.1:0"}},
		{StateDir: t.TempDir(), Peers: []string{"127.0.0.1:1234", "127.0.0.1:1234"}},
	} {
		if _, err := NewNeutrinoBackend(cfg); err == nil {
			t.Fatal("invalid experimental configuration accepted", cfg)
		}
	}
}

func unusedPeer(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := l.Addr().String()
	l.Close()
	return address
}

func TestRealNeutrinoNoPeerCancelAndReopen(t *testing.T) {
	dir := testStateDir(t)
	for attempt := 0; attempt < 3; attempt++ {
		b, err := NewNeutrinoBackend(NeutrinoConfig{StateDir: dir, QuotaRoot: filepath.Dir(dir), Peers: []string{unusedPeer(t)}})
		if err != nil {
			t.Fatal(err)
		}
		s, err := New(context.Background(), b, DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		start := time.Now()
		_, err = s.Block(ctx, *chaincfg.RegressionNetParams.GenesisHash)
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("actual read cancellation: %v", err)
		}
		if time.Since(start) > 3*time.Second {
			t.Fatal("backend did not join promptly")
		}
		if _, err := s.Status(context.Background()); !errors.Is(err, ErrClosed) {
			t.Fatal("cancelled transport reused", err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		t.Logf("attempt=%d real GetBlock deadline stopped service and released database", attempt)
	}
}

func TestRealNeutrinoNodeCancelAndExclusiveOwner(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	dir := testStateDir(t)
	b, err := NewNeutrinoBackend(NeutrinoConfig{StateDir: dir, QuotaRoot: filepath.Dir(dir), Peers: []string{unusedPeer(t)}})
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(ctx, b, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	otherDir := testStateDir(t)
	other, _ := NewNeutrinoBackend(NeutrinoConfig{StateDir: otherDir, QuotaRoot: filepath.Dir(otherDir), Peers: []string{unusedPeer(t)}})
	if err := other.Start(context.Background()); err == nil {
		other.Close()
		t.Fatal("multiple unadmitted services")
	}
	done := make(chan error, 1)
	go func() {
		_, err := s.Block(context.Background(), *chaincfg.RegressionNetParams.GenesisHash)
		done <- err
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("node cancellation left active read")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}
