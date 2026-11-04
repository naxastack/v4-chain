package noderuntime

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	coreadmission "github.com/dydxprotocol/v4-chain/protocol/bitcoin/admission"
)

type continuousSource struct {
	*cancelSource
	driverSource
	closed atomic.Bool
	ready  bool
}

func (s *continuousSource) Status(context.Context) (p2psource.Status, error) {
	return p2psource.Status{Genesis: *chaincfg.RegressionNetParams.GenesisHash, Ready: s.ready}, nil
}

type faultStatusSource struct {
	*continuousSource
	err error
}

func (s *faultStatusSource) Status(context.Context) (p2psource.Status, error) {
	return p2psource.Status{}, s.err
}

func continuousFixture(t *testing.T) *Runtime {
	t.Helper()
	c := validConfig()
	c.Height = -1
	c.Account = "observer"
	c.ChainID = "naxa-test"
	r, e := New(c, nil)
	if e != nil {
		t.Fatal(e)
	}
	r.pollInterval = time.Millisecond
	index, e := registry.NewIndex(c.ChainID, driverPage())
	if e != nil {
		t.Fatal(e)
	}
	r.load = func(context.Context) (*registry.Index, error) { return index, nil }
	path := filepath.Join(t.TempDir(), "db")
	r.openStore = func(p registry.Page) (*store.Store, error) { return store.Open(path, observerStoreConfig(c, p)) }
	return r
}
func TestContinuousDeadlineClosesBeforeBoundedReopen(t *testing.T) {
	r := continuousFixture(t)
	old := &continuousSource{cancelSource: &cancelSource{}}
	good := &continuousSource{cancelSource: &cancelSource{}}
	var opens atomic.Int32
	r.open = func(context.Context) (source, error) {
		n := opens.Add(1)
		if n == 1 {
			return &faultStatusSource{old, context.DeadlineExceeded}, nil
		}
		if !old.closed.Load() {
			t.Error("reopened before old backend joined")
		}
		return good, nil
	}
	if e := r.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	deadline := time.After(3 * time.Second)
	for !r.Snapshot().Assembled {
		select {
		case <-r.done:
			t.Fatal(r.Snapshot())
		case <-deadline:
			t.Fatal("no recovery", r.Snapshot())
		case <-time.After(time.Millisecond):
		}
	}
	if r.Snapshot().SourceRestarts != 1 || opens.Load() != 2 {
		t.Fatal(r.Snapshot(), opens.Load())
	}
	if e := r.Close(); e != nil {
		t.Fatal(e)
	}
	if !good.closed.Load() {
		t.Fatal("replacement backend leaked")
	}
}
func TestContinuousSourceRestartLimit(t *testing.T) {
	r := continuousFixture(t)
	var opens atomic.Int32
	r.open = func(context.Context) (source, error) {
		opens.Add(1)
		return &faultStatusSource{&continuousSource{cancelSource: &cancelSource{}}, context.DeadlineExceeded}, nil
	}
	_ = r.Start(context.Background())
	select {
	case <-r.done:
	case <-time.After(3 * time.Second):
		_ = r.Close()
		t.Fatal("unbounded source restarts")
	}
	if opens.Load() != 4 || r.Snapshot().Phase != "failed" {
		t.Fatal(opens.Load(), r.Snapshot())
	}
	_ = r.Close()
}

type lateFaultSource struct {
	*continuousSource
	failed atomic.Bool
}

func (s *lateFaultSource) Status(ctx context.Context) (p2psource.Status, error) {
	if s.failed.Load() {
		return p2psource.Status{}, p2psource.ErrClosed
	}
	return s.continuousSource.Status(ctx)
}
func TestContinuousFailureInvalidatesAdmission(t *testing.T) {
	r := continuousFixture(t)
	s := &lateFaultSource{continuousSource: &continuousSource{cancelSource: &cancelSource{}, ready: true}}
	r.open = func(context.Context) (source, error) { return s, nil }
	g := chaincfg.RegressionNetParams.GenesisHash
	if e := r.WarmAdmission(coreadmission.AcceptedView{ChainID: "naxa-test", Genesis: coreadmission.Hash(*g), TipHash: coreadmission.Hash(*g)}, nil); e != nil {
		t.Fatal(e)
	}
	_ = r.Start(context.Background())
	until := time.After(3 * time.Second)
	for snapshot, _ := r.LoadAdmissionSnapshot(); snapshot == nil; snapshot, _ = r.LoadAdmissionSnapshot() {
		select {
		case <-r.done:
			t.Fatal(r.Snapshot())
		case <-until:
			_ = r.Close()
			t.Fatal("no local readiness")
		case <-time.After(time.Millisecond):
		}
	}
	s.failed.Store(true)
	select {
	case <-r.done:
	case <-time.After(3 * time.Second):
		_ = r.Close()
		t.Fatal("closed backend retried forever")
	}
	snapshot, _ := r.LoadAdmissionSnapshot()
	if snapshot != nil || r.Snapshot().HeartbeatReady || r.Snapshot().HeartbeatQueued {
		t.Fatal("stale readiness after failure", r.Snapshot())
	}
	_ = r.Close()
}
func (s *continuousSource) Hash(ctx context.Context, h int64) (chainhash.Hash, error) {
	return s.driverSource.Hash(ctx, h)
}
func (s *continuousSource) Block(ctx context.Context, h chainhash.Hash) ([]byte, error) {
	return s.driverSource.Block(ctx, h)
}
func (s *continuousSource) Close() error { s.closed.Store(true); return nil }
func TestContinuousRuntimeDoesNotExitAfterOneObservation(t *testing.T) {
	c := validConfig()
	c.Height = -1
	c.Account = "observer"
	r, e := New(c, nil)
	if e != nil {
		t.Fatal(e)
	}
	r.pollInterval = time.Millisecond
	index, e := registry.NewIndex("naxa-test", driverPage())
	if e != nil {
		t.Fatal(e)
	}
	r.cfg.ChainID = "naxa-test"
	var loads atomic.Int32
	r.load = func(context.Context) (*registry.Index, error) { loads.Add(1); return index, nil }
	s := &continuousSource{cancelSource: &cancelSource{}}
	r.open = func(context.Context) (source, error) { return s, nil }
	path := filepath.Join(t.TempDir(), "db")
	r.openStore = func(p registry.Page) (*store.Store, error) { return store.Open(path, observerStoreConfig(r.cfg, p)) }
	if e = r.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	deadline := time.After(3 * time.Second)
	for {
		v := r.Snapshot()
		if v.Assembled && loads.Load() >= 3 {
			break
		}
		select {
		case <-r.done:
			t.Fatal("continuous worker exited", v)
		case <-deadline:
			t.Fatal("no progress", v)
		case <-time.After(time.Millisecond):
		}
	}
	if !r.Snapshot().Running {
		t.Fatal("not resident")
	}
	if e = r.Close(); e != nil {
		t.Fatal(e)
	}
	if !s.closed.Load() || r.Snapshot().Phase != "stopped" {
		t.Fatal("backend not joined", r.Snapshot())
	}
	db, e := store.Open(path, observerStoreConfig(r.cfg, driverPage()))
	if e != nil {
		t.Fatal("store not released", e)
	}
	_ = db.Close()
}
