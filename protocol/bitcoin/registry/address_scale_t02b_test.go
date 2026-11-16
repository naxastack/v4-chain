package registry

import (
	"context"
	"fmt"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"strings"
	"testing"
	"time"
)

func TestT02BRealAddressScale(t *testing.T) {
	if os.Getenv("NAXA_T02B_SCALE") != "1" {
		t.Skip("explicit serial capacity fixture")
	}
	for _, n := range []int{512, 4096, 8192} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			_, policy, at := derivedFixture(t)
			dir := t.TempDir()
			db, e := leveldb.Open(dir)
			if e != nil {
				t.Fatal(e)
			}
			if e = ConfigureAddressPolicy(db, policy, 0); e != nil {
				t.Fatal(e)
			}
			begin := time.Now()
			for i := 0; i < n; i++ {
				owner := []byte(fmt.Sprintf("user-%06d", i))
				b, e := RequestDerived(db, policy.ChainID, owner, at, policy.Root, testPublicDeriver{})
				if e != nil {
					t.Fatal(i, e)
				}
				if _, e = FinalizeDerived(db, policy.ChainID, owner, b.RequestID, at, policy.Root, testPublicDeriver{}, head(), 1, true); e != nil {
					t.Fatal(i, e)
				}
			}
			installed := time.Since(begin)
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			begin = time.Now()
			summary, e := AuditDerivedState(context.Background(), db)
			if e != nil {
				t.Fatal(e)
			}
			writer := &auditTestWriter{}
			if e = ExportDerivedStateTo(context.Background(), db, writer); e != nil {
				t.Fatal(e)
			}
			auditTime := time.Since(begin)
			runtime.GC()
			runtime.ReadMemStats(&after)
			if summary.Requests != uint64(n) || summary.Registrations != uint64(n) || summary.Revisions != uint64(2*n) {
				t.Fatal(summary)
			}
			if status, e := os.ReadFile("/proc/self/status"); e == nil {
				for _, line := range strings.Split(string(status), "\n") {
					if strings.HasPrefix(line, "VmRSS:") || strings.HasPrefix(line, "VmHWM:") {
						t.Logf("T02B_PROCESS addresses=%d %s", n, line)
					}
				}
			}
			if fds, e := os.ReadDir("/proc/self/fd"); e == nil {
				t.Logf("T02B_PROCESS addresses=%d fd=%d", n, len(fds))
			}
			if path := os.Getenv("NAXA_T02B_HEAP_PROFILE"); path != "" && n == 8192 {
				f, e := os.Create(path)
				if e != nil {
					t.Fatal(e)
				}
				if e = pprof.WriteHeapProfile(f); e != nil {
					f.Close()
					t.Fatal(e)
				}
				if e = f.Close(); e != nil {
					t.Fatal(e)
				}
			}
			if e = db.Close(); e != nil {
				t.Fatal(e)
			}
			db, e = leveldb.Open(dir)
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			last, e := GetDerived(db, []byte(fmt.Sprintf("user-%06d", n-1)))
			if e != nil || last == nil || last.Registration == nil {
				t.Fatal(last, e)
			}
			var disk int64
			if e = filepath.Walk(dir, func(_ string, info os.FileInfo, e error) error {
				if e != nil {
					return e
				}
				if !info.IsDir() {
					disk += info.Size()
				}
				return nil
			}); e != nil {
				t.Fatal(e)
			}
			t.Logf("T02B_SCALE addresses=%d rows=%d logical_bytes=%d disk_bytes=%d export_bytes=%d install=%s audit_export=%s retained_heap_before=%d retained_heap_after=%d", n, summary.Rows, summary.Bytes, disk, writer.bytes, installed, auditTime, before.HeapAlloc, after.HeapAlloc)
		})
	}
}
