package noderuntime

import (
	"context"
	"errors"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
	"sync"
	"testing"
	"time"

	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
)

func validConfig() Config {
	return Config{Enabled: true, ChainID: "naxa-c", API: "http://127.0.0.1:1317", StateDir: "/quota/source", QuotaRoot: "/quota", Peers: []string{"127.0.0.1:18444"}, Height: 1}
}
func TestDisabledHasNoEffects(t *testing.T) {
	r, err := New(Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.open = func(context.Context) (source, error) { t.Fatal("disabled source opened"); return nil, nil }
	r.load = func(context.Context) (*registry.Index, error) { t.Fatal("disabled query"); return nil, nil }
	if err = r.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r.Snapshot().Phase != "disabled" {
		t.Fatal(r.Snapshot())
	}
	_ = r.Close()
	if !r.Snapshot().Stopped {
		t.Fatal("not stopped")
	}
	if r.Start(context.Background()) == nil {
		t.Fatal("restarted closed runtime")
	}
}
func TestInvalidConfigFailsBeforeIO(t *testing.T) {
	for _, change := range []func(*Config){func(c *Config) { c.API = "http://8.8.8.8:1317" }, func(c *Config) { c.API = "http://localhost:1317" }, func(c *Config) { c.Height = -1 }, func(c *Config) { c.Height = 4097 }, func(c *Config) { c.ChainID = "" }, func(c *Config) { c.Peers = nil }, func(c *Config) { c.StateDir = "relative" }} {
		c := validConfig()
		change(&c)
		if _, err := New(c, nil); err == nil {
			t.Fatal("accepted invalid config", c)
		}
	}
}
func TestCloseCancelsAndJoinsRegistryRead(t *testing.T) {
	r, _ := New(validConfig(), nil)
	entered, release := make(chan struct{}), make(chan struct{})
	r.load = func(ctx context.Context) (*registry.Index, error) {
		close(entered)
		<-ctx.Done()
		<-release
		return nil, ctx.Err()
	}
	if err := r.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	<-entered
	done := make(chan struct{})
	go func() { _ = r.Close(); close(done) }()
	select {
	case <-done:
		t.Fatal("Close returned before worker joined")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Close hung")
	}
	if r.Snapshot().Phase != "stopped" || r.Snapshot().Running {
		t.Fatal(r.Snapshot())
	}
}
func TestRegistryUnavailableNeverOpensSource(t *testing.T) {
	r, _ := New(validConfig(), nil)
	r.readyTimeout = 20 * time.Millisecond
	r.load = func(context.Context) (*registry.Index, error) { return nil, errors.New("not synchronized") }
	r.open = func(context.Context) (source, error) { t.Fatal("opened before fixed registry"); return nil, nil }
	_ = r.Start(context.Background())
	<-r.done
	if r.Snapshot().Phase != "failed" {
		t.Fatal(r.Snapshot())
	}
	_ = r.Close()
}
func TestConcurrentStartCloseSnapshot(t *testing.T) {
	for n := 0; n < 50; n++ {
		r, _ := New(validConfig(), nil)
		r.load = func(ctx context.Context) (*registry.Index, error) { <-ctx.Done(); return nil, ctx.Err() }
		var w sync.WaitGroup
		for i := 0; i < 8; i++ {
			w.Add(1)
			go func() { defer w.Done(); _ = r.Start(context.Background()); _ = r.Snapshot(); _ = r.Close() }()
		}
		w.Wait()
		if !r.Snapshot().Stopped || r.Snapshot().Running {
			t.Fatal(r.Snapshot())
		}
	}
}

type cancelSource struct{ entered, closing, release chan struct{} }

func (s *cancelSource) WaitHeight(ctx context.Context, _ int64) error {
	close(s.entered)
	<-ctx.Done()
	return ctx.Err()
}
func (s *cancelSource) Close() error { close(s.closing); <-s.release; return nil }
func (s *cancelSource) Status(context.Context) (p2psource.Status, error) {
	return p2psource.Status{}, nil
}
func (s *cancelSource) Hash(context.Context, int64) (chainhash.Hash, error) {
	return chainhash.Hash{}, errors.New("not ready")
}
func (s *cancelSource) Block(context.Context, chainhash.Hash) ([]byte, error) {
	return nil, errors.New("not ready")
}
func (s *cancelSource) Locate(context.Context, chainhash.Hash) (scan.Located, error) {
	return scan.Located{}, errors.New("not ready")
}
func (s *cancelSource) LocateBefore(context.Context, chainhash.Hash, int64, uint32) (scan.Located, error) {
	return scan.Located{}, errors.New("not ready")
}
func TestCloseWaitsForActualBackendClose(t *testing.T) {
	r, _ := New(validConfig(), nil)
	s := &cancelSource{make(chan struct{}), make(chan struct{}), make(chan struct{})}
	r.load = func(context.Context) (*registry.Index, error) { return &registry.Index{}, nil }
	r.open = func(context.Context) (source, error) { return s, nil }
	_ = r.Start(context.Background())
	<-s.entered
	done := make(chan struct{})
	go func() { _ = r.Close(); close(done) }()
	<-s.closing
	select {
	case <-done:
		t.Fatal("backend not joined")
	case <-time.After(20 * time.Millisecond):
	}
	close(s.release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("close hung")
	}
	if r.Snapshot().Phase != "stopped" {
		t.Fatal(r.Snapshot())
	}
}

type closeErrorSource struct {
	*cancelSource
	err error
}

func (s *closeErrorSource) Close() error { _ = s.cancelSource.Close(); return s.err }
func TestBackendCloseErrorReachesNode(t *testing.T) {
	r, _ := New(validConfig(), nil)
	failure := errors.New("injected storage close failure")
	s := &closeErrorSource{&cancelSource{make(chan struct{}), make(chan struct{}), make(chan struct{})}, failure}
	close(s.release)
	r.load = func(context.Context) (*registry.Index, error) { return &registry.Index{}, nil }
	r.open = func(context.Context) (source, error) { return s, nil }
	_ = r.Start(context.Background())
	<-s.entered
	if err := r.Close(); !errors.Is(err, failure) {
		t.Fatalf("node lost backend close failure: %v", err)
	}
	if err := r.Close(); !errors.Is(err, failure) {
		t.Fatalf("repeat close lost failure: %v", err)
	}
}
