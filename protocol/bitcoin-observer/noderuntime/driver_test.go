package noderuntime

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

type driverSource struct{ unavailable bool }

func (s *driverSource) Hash(ctx context.Context, h int64) (chainhash.Hash, error) {
	if e := ctx.Err(); e != nil {
		return chainhash.Hash{}, e
	}
	if s.unavailable || h != 0 {
		return chainhash.Hash{}, errors.New("not ready")
	}
	return *chaincfg.RegressionNetParams.GenesisHash, nil
}
func (s *driverSource) Block(ctx context.Context, h chainhash.Hash) ([]byte, error) {
	if _, e := s.Hash(ctx, 0); e != nil {
		return nil, e
	}
	var b bytes.Buffer
	e := chaincfg.RegressionNetParams.GenesisBlock.Serialize(&b)
	return b.Bytes(), e
}
func driverPage() registry.Page {
	g := chaincfg.RegressionNetParams.GenesisHash
	s := append([]byte{0, 20}, bytes.Repeat([]byte{1}, 20)...)
	return registry.Page{Snapshot: registry.Ref{ChainID: "naxa-test", Network: "regtest", Genesis: bytes.Clone(g[:]), Height: 1, BlockID: bytes.Repeat([]byte{1}, 32), Version: 1, Digest: bytes.Repeat([]byte{2}, 32), ControlDigest: registry.Digest(g[:], [][]byte{s})}, Anchor: registry.Point{Hash: bytes.Clone(g[:])}, Tip: registry.Point{Hash: bytes.Clone(g[:])}, Controls: [][]byte{s}, Addresses: []registry.Address{{ID: 1, Recipient: "alice", Script: s, Status: "Registered", ScanStartBlock: registry.Point{Hash: bytes.Clone(g[:])}}}, Total: 1}
}
func TestDriverDurableTicksAndSourceFailure(t *testing.T) {
	cfg := store.Config{Domain: [32]byte{1}, Limits: store.Limits{MaxRecords: 1000, MaxBytes: 8 << 20, MaxValueBytes: 1 << 20, MaxBatchBytes: 4 << 20, MaxBatchOps: 1000}}
	path := filepath.Join(t.TempDir(), "db")
	db, e := store.Open(path, cfg)
	if e != nil {
		t.Fatal(e)
	}
	s := &driverSource{}
	d, e := newDriver(db, s, "naxa-test", "observer")
	if e != nil {
		t.Fatal(e)
	}
	p := driverPage()
	index, e := registry.NewIndex("naxa-test", p)
	if e != nil {
		t.Fatal(e)
	}
	// A temporary source outage cannot advance history or fabricate a candidate.
	s.unavailable = true
	if _, e = d.step(context.Background(), index, p.Tip); e == nil {
		t.Fatal("source outage ignored")
	}
	n, _ := d.history.Next()
	if n != 0 {
		t.Fatal(n)
	}
	s.unavailable = false
	got, e := d.step(context.Background(), index, p.Tip)
	if e != nil {
		t.Fatal(e)
	}
	if got.Next != 1 || got.IndexedHash != chaincfg.RegressionNetParams.GenesisHash.String() || !got.Covered || !got.Assembled || got.Phase != "waiting_transport" {
		t.Fatal(got)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	db, e = store.Open(path, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	d, e = newDriver(db, s, "naxa-test", "observer")
	if e != nil {
		t.Fatal(e)
	}
	got, e = d.step(context.Background(), index, p.Tip)
	if e != nil || got.Next != 1 || !got.Assembled {
		t.Fatal(got, e)
	}
	// No D13 transport is installed, so reopen must not turn pending work into ack.
	if e = db.View(func(v store.View) error {
		b, e := v.Get([]byte("outbox/v1/entry/0000000000"))
		if e != nil {
			return e
		}
		if !bytes.Contains(b, []byte("Pending")) {
			t.Fatalf("unexpected header receipt: %s", b)
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if !d.history.BoundTo(db) {
		t.Fatal(history.ErrHistory)
	}
}
func TestDriverDoesNotQueueLegacyHealthForAnEmptyRegistry(t *testing.T) {
	cfg := store.Config{Domain: [32]byte{1}, Limits: store.Limits{MaxRecords: 1000, MaxBytes: 8 << 20, MaxValueBytes: 1 << 20, MaxBatchBytes: 4 << 20, MaxBatchOps: 1000}}
	db, e := store.Open(filepath.Join(t.TempDir(), "db"), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	s := &continuousSource{cancelSource: &cancelSource{}, ready: true}
	d, e := newDriver(db, s, "naxa-test", "observer")
	if e != nil {
		t.Fatal(e)
	}
	p := driverPage()
	p.Addresses = nil
	p.Total = 0
	p.Snapshot.Version = 0
	index, e := registry.NewIndex("naxa-test", p)
	if e != nil {
		t.Fatal(e)
	}
	result, e := d.step(context.Background(), index, p.Tip)
	if e != nil || result.HeartbeatReady || result.HeartbeatQueued || result.Assembled || result.Phase != "waiting_registrations" {
		t.Fatal(result, e)
	}
}
