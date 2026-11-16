package registry

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Counts calls that actually cross the cache boundary into the real pinned DB.
// This is a logical lookup count, not a physical filesystem I/O count.
type countingPinnedReader struct {
	RegistryScriptReader
	lookups int
}

func (r *countingPinnedReader) Lookup(ctx context.Context, script []byte) (Address, bool, error) {
	r.lookups++
	return r.RegistryScriptReader.Lookup(ctx, script)
}

// This is a storage/streaming test, not cryptographic derivation or node admission.
// Every address lives in the real DB; only 64 positive results may be cached.
func TestMVCCPagedScaleAndBoundedCache(t *testing.T) {
	counts := []int{0, 100, 101, 1024, 4096}
	if os.Getenv("NAXA_T02B_SCALE") == "1" {
		counts = []int{512, 4096, 8192}
	}
	for _, count := range counts {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			ctx := context.Background()
			source, e := leveldb.Open(filepath.Join(t.TempDir(), "source"))
			if e != nil {
				t.Fatal(e)
			}
			defer source.Close()
			ref := emptyWireRef(t)
			point, _ := hex.DecodeString("0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798")
			root := core.AddressRoot{WalletID: ref.State.WalletId, RootID: bytes.Repeat([]byte{2}, 32), Point: point, ChainCode: bytes.Repeat([]byte{3}, 32), Epoch: 1}
			policy := core.AddressPolicy{Format: 2, ChainID: "naxa", Network: "regtest", Genesis: ref.State.BitcoinGenesis, Root: root, GenerationRule: 1, Enabled: true}
			if e = core.ConfigureAddressPolicy(source, policy, 0); e != nil {
				t.Fatal(e)
			}
			scripts := make([][]byte, 0, count)
			at := core.Block{Height: 1, Hash: bytes.Repeat([]byte{9}, 32)}
			for i := 0; i < count; i++ {
				owner := []byte(fmt.Sprintf("owner-%06d", i))
				b, e := core.RequestDerived(source, "naxa", owner, at, root, publicTestDeriver{})
				if e != nil {
					t.Fatal(i, e)
				}
				_, e = core.FinalizeDerived(source, "naxa", owner, b.RequestID, at, root, publicTestDeriver{}, &core.Point{Hash: ref.ScanAnchor.Hash}, 1, true)
				if e != nil {
					t.Fatal(i, e)
				}
				scripts = append(scripts, bytes.Clone(b.Script))
			}
			m, e := core.CaptureManifestV2(source)
			if e != nil {
				t.Fatal(e)
			}
			ref.State = rw.StateFromCore(m, root.WalletID, 1)
			ref.SnapshotDigest, e = rw.SnapshotDigest(ref)
			if e != nil {
				t.Fatal(e)
			}
			cfg := durableConfig()
			cfg.Limits.MaxRecords = 250000
			cfg.Limits.MaxBytes = 512 << 20
			cfg.Limits.MaxValueBytes = 8 << 20
			cfg.Limits.MaxBatchBytes = 32 << 20
			cfg.Limits.MaxBatchOps = 100000
			indexPath := filepath.Join(t.TempDir(), "index")
			db, e := store.Open(indexPath, cfg)
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			index, e := NewRegistryDB(db, func(b []byte) (string, error) { return string(b), nil })
			if e != nil {
				t.Fatal(e)
			}
			id, e := index.BeginInstall(ctx, ref, nil)
			if e != nil {
				t.Fatal(e)
			}
			pages := 0
			var maxPageAlloc uint64
			started := time.Now()
			for after := uint64(0); after < m.Revision; {
				var before, afterMem runtime.MemStats
				runtime.ReadMemStats(&before)
				page, e := core.PagePublicRevisions(source, m, after, 128)
				if e != nil {
					t.Fatal(e)
				}
				if len(page.Events) == 0 || len(page.Events) > 128 {
					t.Fatal("unbounded or stalled page")
				}
				events := make([]rw.PublicRegistryRevisionV2, len(page.Events))
				for i, v := range page.Events {
					events[i] = rw.RevisionFromCore(v)
				}
				if e = index.ApplyPage(ctx, id, events); e != nil {
					t.Fatal(e)
				}
				runtime.ReadMemStats(&afterMem)
				allocated := afterMem.TotalAlloc - before.TotalAlloc
				if allocated > maxPageAlloc {
					maxPageAlloc = allocated
				}
				if allocated > 32<<20 {
					t.Fatal("single page allocation exceeds 32 MiB local budget", allocated)
				}
				after = page.Events[len(page.Events)-1].Revision
				pages++
			}
			if e = index.Activate(ctx, id); e != nil {
				t.Fatal(e)
			}
			pin, e := index.OpenActive(ctx)
			if e != nil {
				t.Fatal(e)
			}
			counted := &countingPinnedReader{RegistryScriptReader: pin}
			cached, e := NewCachedReader(counted, 64, 1<<20)
			if e != nil {
				t.Fatal(e)
			}
			defer cached.Close()
			if len(scripts) > 0 {
				if _, ok, e := cached.Lookup(ctx, scripts[0]); e != nil || !ok {
					t.Fatal(e)
				}
				if _, ok, e := cached.Lookup(ctx, scripts[0]); e != nil || !ok || counted.lookups != 1 {
					t.Fatal("cache hit crossed into real DB", counted.lookups, e)
				}
			}
			for pass := 0; pass < 2; pass++ {
				for i, script := range scripts {
					a, ok, e := cached.Lookup(ctx, script)
					if e != nil || !ok || a.Recipient != fmt.Sprintf("owner-%06d", i) {
						t.Fatal(i, a, ok, e)
					}
					entries, used := cached.CacheUsage()
					if entries > 64 || used > 1<<20 {
						t.Fatal("cache exceeded budget", entries, used)
					}
				}
			}
			wantReads := count
			if count > 64 {
				wantReads = 2 * count
			}
			if counted.lookups != wantReads {
				t.Fatal("real DB lookup count mismatch", counted.lookups, wantReads)
			}
			entries, used := cached.CacheUsage()
			t.Logf("addresses=%d revisions=%d pages=%d cache_entries=%d cache_bytes=%d max_page_alloc=%d real_db_lookups=%d elapsed=%s", count, m.Revision, pages, entries, used, maxPageAlloc, counted.lookups, time.Since(started))
			if e = cached.Close(); e != nil {
				t.Fatal(e)
			}
			if e = db.Close(); e != nil {
				t.Fatal(e)
			}
			runtime.GC()
			var beforeRestart, afterRestart runtime.MemStats
			runtime.ReadMemStats(&beforeRestart)
			restartAt := time.Now()
			reopened, e := store.Open(indexPath, cfg)
			if e != nil {
				t.Fatal(e)
			}
			defer reopened.Close()
			restored, e := NewRegistryDB(reopened, func(b []byte) (string, error) { return string(b), nil })
			if e != nil {
				t.Fatal(e)
			}
			restoredPin, e := restored.OpenActive(ctx)
			if e != nil {
				t.Fatal(e)
			}
			restoredCache, e := NewCachedReader(restoredPin, 64, 1<<20)
			if e != nil {
				t.Fatal(e)
			}
			defer restoredCache.Close()
			openElapsed := time.Since(restartAt)
			for i, script := range scripts {
				a, ok, e := restoredCache.Lookup(ctx, script)
				if e != nil || !ok || a.Recipient != fmt.Sprintf("owner-%06d", i) {
					t.Fatal("durable address lost on restart", i, ok, e)
				}
			}
			cachedRows, cachedBytes := restoredCache.CacheUsage()
			if cachedRows > 64 || cachedBytes > 1<<20 {
				t.Fatal("restart expanded cache", cachedRows, cachedBytes)
			}
			runtime.GC()
			runtime.ReadMemStats(&afterRestart)
			t.Logf("restart_addresses=%d open_elapsed=%s with_queries_elapsed=%s retained_heap_delta=%d cache_entries=%d", count, openElapsed, time.Since(restartAt), int64(afterRestart.HeapAlloc)-int64(beforeRestart.HeapAlloc), cachedRows)

		})
	}
}
