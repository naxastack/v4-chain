package noderuntime

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/cosmos/gogoproto/jsonpb"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
)

func emptyRuntimeRef(t *testing.T) rw.RegistrySnapshotRefV2 {
	t.Helper()
	g := chaincfg.RegressionNetParams.GenesisHash
	wallet := bytes.Repeat([]byte{7}, 32)
	m := core.RegistryManifestV2{Format: 2, ChainID: "naxa-test", Network: "regtest", Genesis: g[:], RootBindingDigest: bytes.Repeat([]byte{1}, 32), PolicyVersion: 1}
	m, e := core.InitialPublicManifest(m, wallet, 1)
	if e != nil {
		t.Fatal(e)
	}
	ref := rw.RegistrySnapshotRefV2{State: rw.StateFromCore(m, wallet, 1), NaxaHeight: 1, NaxaBlockId: bytes.Repeat([]byte{1}, 32), ScanAnchor: rw.RegistryHeaderV2{Hash: g[:]}, AcceptedTip: rw.RegistryHeaderV2{Hash: g[:]}, DigestAlgorithm: rw.DigestAlgorithmV2}
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	return ref
}
func TestContinuousV2UsesEmbeddedSourceAndHostCodec(t *testing.T) {
	ref := emptyRuntimeRef(t)
	encoded, e := (&jsonpb.Marshaler{OrigName: true}).MarshalToString(&ref)
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cosmos/base/tendermint/v1beta1/syncing":
			w.Write([]byte(`{"syncing":false}`))
		case "/naxa/btcbridge/v2/tss-address-policy":
			w.Write([]byte(`{"configured":true}`))
		case "/naxa/btcbridge/v2/registry-manifest":
			w.Write([]byte(`{"snapshot":` + encoded + `}`))
		default:
			t.Errorf("unexpected legacy/page request: %s", r.URL)
			http.Error(w, "unexpected", 500)
		}
	}))
	defer server.Close()
	config := validConfig()
	config.Height = -1
	config.ChainID = "naxa-test"
	config.Account = "observer"
	config.API = server.URL
	r, e := New(config, nil)
	if e != nil {
		t.Fatal(e)
	}
	r.pollInterval = time.Millisecond
	r.readyTimeout = 3 * time.Second
	src := &continuousSource{cancelSource: &cancelSource{}, ready: true}
	r.open = func(context.Context) (source, error) { return src, nil }
	path := filepath.Join(t.TempDir(), "db")
	r.openStore = func(page registry.Page) (*store.Store, error) {
		if page.V2 == nil || len(page.Addresses) != 0 {
			t.Error("runtime requested full legacy image")
		}
		return store.Open(path, observerStoreConfig(config, page))
	}
	if e = r.SetRegistryAddressCodec(func(b []byte) (string, error) { return string(b), nil }); e != nil {
		t.Fatal(e)
	}
	if e = r.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	deadline := time.After(4 * time.Second)
	for !r.Snapshot().Assembled {
		select {
		case <-r.done:
			t.Fatal(r.Snapshot())
		case <-deadline:
			t.Fatal("v2 bootstrap did not assemble", r.Snapshot())
		case <-time.After(time.Millisecond):
		}
	}
	if e = r.SetRegistryAddressCodec(func(b []byte) (string, error) { return string(b), nil }); e == nil {
		t.Fatal("changed codec after Start")
	}
	if e = r.Close(); e != nil {
		t.Fatal(e)
	}
	if !src.closed.Load() {
		t.Fatal("embedded source not closed")
	}
}
func TestV2PolicyQueryErrorDoesNotFallBackToLegacy(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cosmos/base/tendermint/v1beta1/syncing" {
			w.Write([]byte(`{"syncing":false}`))
			return
		}
		http.Error(w, "unavailable", 503)
	}))
	defer server.Close()
	config := validConfig()
	config.API = server.URL
	r, e := New(config, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	r.load = func(context.Context) (*registry.Index, error) {
		t.Fatal("query failure fell back to legacy")
		return nil, nil
	}
	if e = r.SetRegistryAddressCodec(func(b []byte) (string, error) { return string(b), nil }); e != nil {
		t.Fatal(e)
	}
	if _, e = r.loadFrame(context.Background()); e == nil {
		t.Fatal("query failure accepted")
	}
}

func TestV2StartupReportsMigrationWithoutRebindingLegacyStore(t *testing.T) {
	config := validConfig()
	parent := t.TempDir()
	config.StateDir = filepath.Join(parent, "source")
	config.QuotaRoot = parent
	config.ChainID = "naxa-test"
	config.Height = -1
	config.Account = "observer"
	old := observerStoreConfig(config, driverPage())
	path := config.StateDir + "-observer"
	db, e := store.Open(path, old)
	if e != nil {
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	runtime, e := New(config, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer runtime.Close()
	ref, e := registry.RefFromWire(emptyRuntimeRef(t))
	if e != nil {
		t.Fatal(e)
	}
	if db, e = runtime.openStore(registry.PageFromV2(ref)); !errors.Is(e, ErrRegistryMigrationRequired) {
		if db != nil {
			db.Close()
		}
		t.Fatal("healthy legacy store misreported or rebound", e)
	}
	db, e = store.Open(path, old)
	if e != nil {
		t.Fatal("legacy store no longer opens", e)
	}
	db.Close()
}

type deadlineRegistrySource struct{ ref rw.RegistrySnapshotRefV2 }

func (s deadlineRegistrySource) ConfiguredV2(context.Context) (bool, error) { return true, nil }
func (s deadlineRegistrySource) ManifestV2(context.Context) (rw.RegistrySnapshotRefV2, error) {
	return s.ref, nil
}
func (s deadlineRegistrySource) RevisionsV2(context.Context, rw.RegistrySnapshotRefV2, uint64, uint32) ([]rw.PublicRegistryRevisionV2, uint64, bool, error) {
	return nil, 0, false, context.DeadlineExceeded
}
func TestV2RegistryPageDeadlineDoesNotRestartHealthyP2PSource(t *testing.T) {
	config := validConfig()
	config.Height = -1
	config.ChainID = "naxa-test"
	config.Account = "observer"
	runtime, e := New(config, nil)
	if e != nil {
		t.Fatal(e)
	}
	runtime.pollInterval = 5 * time.Millisecond
	if e = runtime.SetRegistryAddressCodec(func(b []byte) (string, error) { return string(b), nil }); e != nil {
		t.Fatal(e)
	}
	ref := emptyRuntimeRef(t)
	ref.State.Revision = 1
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	runtime.registryQuery = deadlineRegistrySource{ref}
	src := &continuousSource{cancelSource: &cancelSource{}, ready: true}
	var opens atomic.Int32
	runtime.open = func(context.Context) (source, error) { opens.Add(1); return src, nil }
	path := filepath.Join(t.TempDir(), "db")
	runtime.openStore = func(page registry.Page) (*store.Store, error) {
		return store.Open(path, observerStoreConfig(config, page))
	}
	if e = runtime.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	defer runtime.Close()
	deadline := time.After(4 * time.Second)
	for runtime.Snapshot().Error == "" {
		select {
		case <-deadline:
			t.Fatal("missing registry timeout diagnostic")
		case <-time.After(time.Millisecond):
		}
	}
	time.Sleep(80 * time.Millisecond)
	if opens.Load() != 1 || runtime.Snapshot().SourceRestarts != 0 || src.closed.Load() {
		t.Fatal("registry deadline was attributed to P2P", opens.Load(), runtime.Snapshot())
	}
}

func TestContinuousV2WaitsForDelayedRegistryBeyondProbeDeadline(t *testing.T) {
	var configured atomic.Bool
	var opens atomic.Int32
	ref := emptyRuntimeRef(t)
	encoded, e := (&jsonpb.Marshaler{OrigName: true}).MarshalToString(&ref)
	if e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cosmos/base/tendermint/v1beta1/syncing":
			w.Write([]byte(`{"syncing":false}`))
		case "/naxa/btcbridge/v2/tss-address-policy":
			if !configured.Load() {
				http.Error(w, "not configured yet", 503)
				return
			}
			w.Write([]byte(`{"configured":true}`))
		case "/naxa/btcbridge/v2/registry-manifest":
			w.Write([]byte(`{"snapshot":` + encoded + `}`))
		default:
			t.Errorf("unexpected legacy/page request: %s", r.URL)
			http.Error(w, "unexpected", 500)
		}
	}))
	defer server.Close()
	config := validConfig()
	config.Height = -1
	config.ChainID = "naxa-test"
	config.Account = "observer"
	config.API = server.URL
	r, e := New(config, nil)
	if e != nil {
		t.Fatal(e)
	}
	r.pollInterval = time.Millisecond
	r.readyTimeout = 20 * time.Millisecond
	src := &continuousSource{cancelSource: &cancelSource{}, ready: true}
	r.open = func(context.Context) (source, error) { opens.Add(1); return src, nil }
	path := filepath.Join(t.TempDir(), "db")
	r.openStore = func(page registry.Page) (*store.Store, error) {
		if page.V2 == nil || len(page.Addresses) != 0 {
			t.Error("runtime requested full legacy image")
		}
		return store.Open(path, observerStoreConfig(config, page))
	}
	if e = r.SetRegistryAddressCodec(func(b []byte) (string, error) { return string(b), nil }); e != nil {
		t.Fatal(e)
	}
	if e = r.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	select {
	case <-r.done:
		t.Fatal("registry wait terminated before governance configured it", r.Snapshot())
	case <-time.After(80 * time.Millisecond):
	}
	if opens.Load() != 0 {
		t.Fatal("backend opened without valid registry")
	}
	configured.Store(true)
	deadline := time.After(4 * time.Second)
	for !r.Snapshot().Assembled {
		select {
		case <-r.done:
			t.Fatal(r.Snapshot())
		case <-deadline:
			t.Fatal("v2 bootstrap did not assemble", r.Snapshot())
		case <-time.After(time.Millisecond):
		}
	}
	if e = r.SetRegistryAddressCodec(func(b []byte) (string, error) { return string(b), nil }); e == nil {
		t.Fatal("changed codec after Start")
	}
	if e = r.Close(); e != nil {
		t.Fatal(e)
	}
	if opens.Load() != 1 {
		t.Fatal("unexpected backend opens", opens.Load())
	}
	if !src.closed.Load() {
		t.Fatal("embedded source not closed")
	}
}

func TestContinuousRegistryWaitCancellationJoinsBeforeBackendOpen(t *testing.T) {
	c := validConfig()
	c.Height = -1
	c.Account = "observer"
	r, e := New(c, nil)
	if e != nil {
		t.Fatal(e)
	}
	r.readyTimeout = 20 * time.Millisecond
	var opens atomic.Int32
	r.load = func(ctx context.Context) (*registry.Index, error) { <-ctx.Done(); return nil, ctx.Err() }
	r.open = func(context.Context) (source, error) { opens.Add(1); return nil, errors.New("must not open") }
	if e = r.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	select {
	case <-r.done:
		t.Fatal("registry wait terminated", r.Snapshot())
	case <-time.After(80 * time.Millisecond):
	}
	start := time.Now()
	if e = r.Close(); e != nil {
		t.Fatal(e)
	}
	if time.Since(start) > time.Second || opens.Load() != 0 {
		t.Fatal("cancel did not join without backend", opens.Load())
	}
}
