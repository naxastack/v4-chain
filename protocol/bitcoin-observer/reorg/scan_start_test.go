package reorg

import (
	"bytes"
	"context"
	"errors"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"path/filepath"
	"testing"
)

func TestResolveScanStartBoundedRestartAndMissingMaterial(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "db")
	db, err := store.Open(path, config())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { db.Close() }()
	g := *chaincfg.RegressionNetParams.GenesisHash
	s := &source{hashes: []chainhash.Hash{g}, raw: map[chainhash.Hash][]byte{}}
	old := g
	for n := uint32(1); n <= 4; n++ {
		b := child(old, n)
		var raw bytes.Buffer
		b.Serialize(&raw)
		old = b.BlockHash()
		s.raw[old] = raw.Bytes()
		selected := child(s.hashes[len(s.hashes)-1], n+100)
		s.hashes = append(s.hashes, selected.BlockHash())
	}
	original := registry.Point{Height: 4, Hash: old[:]}
	tipHash := s.hashes[4]
	tip := registry.Point{Height: 4, Hash: tipHash[:]}
	missing := s.raw[old]
	delete(s.raw, old)
	if _, err = ResolveScanStart(ctx, db, s, original, tip, 1); !errors.Is(err, ErrScanStartWaiting) {
		t.Fatal("missing history advanced", err)
	}
	s.raw[old] = missing
	if _, err = ResolveScanStart(ctx, db, s, original, tip, 1); !errors.Is(err, ErrScanStartWaiting) {
		t.Fatal("one step completed four-block search", err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = store.Open(path, config())
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 2; n++ {
		if _, err = ResolveScanStart(ctx, db, s, original, tip, 1); !errors.Is(err, ErrScanStartWaiting) {
			t.Fatal(n, err)
		}
	}
	// The fourth parent has now been reached; the fifth call checks genesis.
	if _, err = ResolveScanStart(ctx, db, s, original, tip, 1); !errors.Is(err, ErrScanStartWaiting) {
		t.Fatal(err)
	}
	got, err := ResolveScanStart(ctx, db, s, original, tip, 1)
	if err != nil || got.Height != 0 || !bytes.Equal(got.Hash, g[:]) {
		t.Fatal(got, err)
	}
	before := revision(t, db)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = ResolveScanStart(cancelled, db, s, original, tip, 1); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if revision(t, db) != before {
		t.Fatal("cancelled search mutated DB")
	}
	if _, err = ResolveScanStart(ctx, db, s, original, tip, 129); !errors.Is(err, store.ErrConfig) {
		t.Fatal("unbounded search admitted", err)
	}
}

type ancestryCountingSource struct {
	*source
	calls int
}

func (s *ancestryCountingSource) Block(ctx context.Context, h chainhash.Hash) ([]byte, error) {
	s.calls++
	return s.source.Block(ctx, h)
}
func TestScanStartCorruptRetainedBlockDoesNotBecomeNetworkMiss(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "db"), config())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	g := *chaincfg.RegressionNetParams.GenesisHash
	old := child(g, 1)
	hash := old.BlockHash()
	var raw bytes.Buffer
	old.Serialize(&raw)
	selected := child(g, 2).BlockHash()
	s := &ancestryCountingSource{source: &source{hashes: []chainhash.Hash{g, selected}, raw: map[chainhash.Hash][]byte{hash: raw.Bytes()}}}
	_, err = db.Update(revision(t, db), func(tx *store.Tx) error { return tx.Put([]byte("history/v1/block/"+hash.String()), []byte("corrupt")) })
	if err != nil {
		t.Fatal(err)
	}
	_, err = ResolveScanStart(ctx, db, s, registry.Point{Height: 1, Hash: hash[:]}, registry.Point{Height: 1, Hash: selected[:]}, 128)
	if !errors.Is(err, history.ErrHistory) || s.calls != 0 {
		t.Fatal("corruption masked by fetch", err, s.calls)
	}
}

// A resolved origin must survive extensions but be re-evaluated on another fork.
func TestResolveScanStartAcrossRepeatedForks(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(filepath.Join(t.TempDir(), "db"), config())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	g := *chaincfg.RegressionNetParams.GenesisHash
	old := []chainhash.Hash{g}
	raw := map[chainhash.Hash][]byte{}
	for n := uint32(1); n <= 4; n++ {
		b := child(old[len(old)-1], n)
		var data bytes.Buffer
		if err := b.Serialize(&data); err != nil {
			t.Fatal(err)
		}
		h := b.BlockHash()
		old = append(old, h)
		raw[h] = data.Bytes()
	}
	selected := append([]chainhash.Hash(nil), old[:2]...)
	for n := uint32(2); n <= 4; n++ {
		selected = append(selected, child(selected[len(selected)-1], n+100).BlockHash())
	}
	source := &ancestryCountingSource{source: &source{hashes: selected, raw: raw}}
	original := registry.Point{Height: 4, Hash: old[4][:]}
	tip := func() registry.Point {
		h := source.hashes[len(source.hashes)-1]
		return registry.Point{Height: uint32(len(source.hashes) - 1), Hash: h[:]}
	}
	got, err := ResolveScanStart(ctx, db, source, original, tip(), 128)
	if err != nil || got.Height != 1 || !bytes.Equal(got.Hash, old[1][:]) {
		t.Fatal(got, err)
	}
	calls := source.calls
	source.hashes = append(source.hashes, child(source.hashes[4], 105).BlockHash())
	got, err = ResolveScanStart(ctx, db, source, original, tip(), 128)
	if err != nil || got.Height != 1 || source.calls != calls {
		t.Fatal("extension restarted resolved search", got, err, source.calls, calls)
	}
	source.hashes = []chainhash.Hash{g}
	for n := uint32(1); n <= 5; n++ {
		source.hashes = append(source.hashes, child(source.hashes[len(source.hashes)-1], n+200).BlockHash())
	}
	got, err = ResolveScanStart(ctx, db, source, original, tip(), 128)
	if err != nil || got.Height != 0 || !bytes.Equal(got.Hash, g[:]) || source.calls <= calls {
		t.Fatal("second fork reused stale ancestor", got, err)
	}
}
