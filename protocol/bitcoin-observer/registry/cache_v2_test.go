package registry

import (
	"bytes"
	"context"
	"errors"
	"github.com/btcsuite/btcd/chaincfg"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"sync"
	"testing"
)

type countingScriptReader struct {
	ref           SnapshotRefV2
	reads, closes int
	failure       error
}

func (r *countingScriptReader) Ref() SnapshotRefV2 { return r.ref }
func (r *countingScriptReader) Lookup(_ context.Context, s []byte) (Address, bool, error) {
	r.reads++
	if r.failure != nil {
		return Address{}, false, r.failure
	}
	if s[0] == 0 {
		return Address{}, false, nil
	}
	return Address{ID: uint64(s[0]), Recipient: "alice", Script: bytes.Clone(s), ScanStartBlock: Point{Hash: bytes.Repeat([]byte{1}, 32)}, Status: "Registered"}, true, nil
}
func (r *countingScriptReader) Controlled(_ context.Context, s []byte) (bool, error) {
	r.reads++
	return s[0] != 0, r.failure
}
func (r *countingScriptReader) Close() error { r.closes++; return nil }
func cacheRef() SnapshotRefV2 {
	g := chaincfg.RegressionNetParams.GenesisHash
	return SnapshotRefV2{Manifest: core.RegistryManifestV2{Format: 2, ChainID: "naxa", Network: "regtest", Genesis: g[:], RootBindingDigest: bytes.Repeat([]byte{1}, 32), PolicyVersion: 1, EventDigest: bytes.Repeat([]byte{2}, 32), ControlDigest: bytes.Repeat([]byte{3}, 32)}, Height: 1, BlockID: bytes.Repeat([]byte{4}, 32), Anchor: Point{Hash: g[:]}}
}
func TestRegistryCacheHitsMissesEvictionAndCopies(t *testing.T) {
	db := &countingScriptReader{ref: cacheRef()}
	c, e := NewCachedReader(db, 2, 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	ctx := context.Background()
	a, ok, e := c.Lookup(ctx, []byte{1})
	if e != nil || !ok {
		t.Fatal(e)
	}
	a.Script[0] = 99
	a.ScanStartBlock.Hash[0] = 99
	a, ok, e = c.Lookup(ctx, []byte{1})
	if e != nil || !ok || a.Script[0] != 1 || a.ScanStartBlock.Hash[0] != 1 || db.reads != 1 {
		t.Fatal("hit did not own buffers", a, db.reads, e)
	}
	for i := 0; i < 2; i++ {
		if _, ok, e = c.Lookup(ctx, []byte{0}); e != nil || ok {
			t.Fatal(e)
		}
	}
	if db.reads != 3 {
		t.Fatal("negative result cached", db.reads)
	}
	c.Lookup(ctx, []byte{2})
	c.Lookup(ctx, []byte{3})
	before := db.reads
	c.Lookup(ctx, []byte{1})
	if db.reads != before+1 {
		t.Fatal("LRU did not evict")
	}
	if entries, used := c.CacheUsage(); entries > 2 || used > 1<<20 {
		t.Fatal(entries, used)
	}
}
func TestRegistryCacheFailureCancellationAndClose(t *testing.T) {
	db := &countingScriptReader{ref: cacheRef(), failure: errors.New("DB unavailable")}
	c, e := NewCachedReader(db, 64, 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = c.Lookup(context.Background(), []byte{1}); !errors.Is(e, db.failure) {
		t.Fatal(e)
	}
	if _, e = c.Controlled(context.Background(), []byte{1}); !errors.Is(e, db.failure) {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	before := db.reads
	if _, _, e = c.Lookup(ctx, []byte{1}); !errors.Is(e, context.Canceled) || before != db.reads {
		t.Fatal(e)
	}
	db.failure = nil
	var wg sync.WaitGroup
	for n := 0; n < 12; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				if _, _, e := c.Lookup(context.Background(), []byte{1}); e != nil {
					t.Error(e)
				}
			}
		}()
	}
	wg.Wait()
	if e = c.Close(); e != nil {
		t.Fatal(e)
	}
	if e = c.Close(); e != nil || db.closes != 1 {
		t.Fatal(db.closes, e)
	}
	if _, _, e = c.Lookup(context.Background(), []byte{1}); e == nil {
		t.Fatal("closed cache remained readable")
	}
}
func TestContentViewIDIgnoresLocatorButBindsSafety(t *testing.T) {
	a := cacheRef()
	b := cacheRef()
	b.Height++
	b.BlockID[0] ^= 1
	b.Tip.Height = 2
	x, e := a.ContentViewID()
	if e != nil {
		t.Fatal(e)
	}
	y, e := b.ContentViewID()
	if e != nil || x != y {
		t.Fatal("height-only update invalidated content", e)
	}
	b.Manifest.SafetyStateVersion++
	b.Manifest.Paused = true
	y, e = b.ContentViewID()
	if e != nil || x == y {
		t.Fatal("safety state did not invalidate cache", e)
	}
}

func TestRegistryCacheLocatorRefreshKeepsEntriesAndLegacyDigestOwned(t *testing.T) {
	ref := cacheRef()
	ref.Manifest.LegacyDigest = bytes.Repeat([]byte{8}, 32)
	db := &countingScriptReader{ref: ref}
	cache, e := NewCachedReader(db, 64, 1<<20)
	if e != nil {
		t.Fatal(e)
	}
	defer cache.Close()
	if _, _, e = cache.Lookup(context.Background(), []byte{1}); e != nil {
		t.Fatal(e)
	}
	reads := db.reads
	changed := cache.Ref()
	changed.Manifest.LegacyDigest[0] = 99
	if cache.Ref().Manifest.LegacyDigest[0] != 8 {
		t.Fatal("legacy digest aliased")
	}
	fresh := cache.Ref()
	fresh.Height++
	fresh.BlockID = bytes.Repeat([]byte{9}, 32)
	if e = cache.RefreshLocator(fresh); e != nil {
		t.Fatal(e)
	}
	if _, _, e = cache.Lookup(context.Background(), []byte{1}); e != nil || db.reads != reads {
		t.Fatal("height refresh cleared cache", e)
	}
	fresh.Manifest.Revision++
	if e = cache.RefreshLocator(fresh); e == nil {
		t.Fatal("different content reused cache")
	}
}
