//go:build linux

package broadcast

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestLiveBroadcastJournalENOSPC(t *testing.T) {
	if os.Getenv("NAXA_BROADCAST_ENOSPC_LIVE") != "1" {
		t.Skip("explicit dedicated tmpfs ENOSPC admission required")
	}
	root := os.Getenv("NAXA_P2P_QUOTA_ROOT")
	if !filepath.IsAbs(root) || filepath.Clean(root) != root {
		t.Fatal("explicit clean quota root required")
	}
	var fs unix.Statfs_t
	if e := unix.Statfs(root, &fs); e != nil || uint64(fs.Type) != uint64(unix.TMPFS_MAGIC) || fs.Blocks*uint64(fs.Bsize) > 1<<30 {
		t.Fatal("dedicated tmpfs <= 1 GiB required", e)
	}
	data, e := os.ReadFile("/proc/meminfo")
	if e != nil {
		t.Fatal(e)
	}
	var available uint64
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "MemAvailable:") {
			v := strings.Fields(line)
			available, _ = strconv.ParseUint(v[1], 10, 64)
		}
	}
	if available < 2*1024*1024 {
		t.Fatal("at least 2 GiB available RAM required before bounded fill")
	}
	// Refuse to interfere with any still-running node, even outside this test.
	entries, _ := os.ReadDir("/proc")
	for _, p := range entries {
		if _, e := strconv.Atoi(p.Name()); e != nil {
			continue
		}
		raw, e := os.ReadFile(filepath.Join("/proc", p.Name(), "cmdline"))
		if e != nil {
			continue
		}
		first := strings.SplitN(string(raw), string([]byte{0}), 2)[0]
		if filepath.Base(first) == "dydxprotocold" {
			t.Fatal("node still active; ENOSPC must wait", p.Name())
		}
	}
	for _, stage := range []string{"before-send", "after-send"} {
		t.Run(stage, func(t *testing.T) {
			dir, e := os.MkdirTemp(root, "d19-t06-enospc-")
			if e != nil {
				t.Fatal(e)
			}
			if filepath.Dir(dir) != root || !strings.HasPrefix(filepath.Base(dir), "d19-t06-enospc-") {
				t.Fatal("unsafe test directory")
			}
			defer os.RemoveAll(dir)
			j, e := OpenJournal(dir, testDomain())
			if e != nil {
				t.Fatal(e)
			}
			defer j.Close()
			before, e := os.ReadFile(filepath.Join(dir, "journal.json"))
			if e != nil {
				t.Fatal(e)
			}
			filler := filepath.Join(dir, "owned-fill")
			release := func() { _ = os.Remove(filler) }
			defer release()
			fill := func() {
				t.Helper()
				f, e := os.OpenFile(filler, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
				if e != nil {
					t.Fatal(e)
				}
				defer f.Close()
				if e = unix.Statfs(root, &fs); e != nil {
					t.Fatal(e)
				}
				size := fs.Bavail * uint64(fs.Bsize)
				if size < 1<<20 || size > 1<<30 {
					t.Fatal("unexpected available quota", size)
				}
				if e = unix.Fallocate(int(f.Fd()), 0, 0, int64(size)); e != nil {
					t.Fatal("bounded tmpfs reservation", e)
				}
				if e = unix.Statfs(root, &fs); e != nil || fs.Bavail != 0 {
					t.Fatal("quota not exhausted", fs.Bavail, e)
				}
				t.Logf("dedicated_tmpfs_reserved_bytes=%d root_not_filled=true", size)
			}
			reader := &paymentReader{domain: testDomain(), ids: [][32]byte{{1}}}
			sender := &paymentSender{}
			runner, e := NewRunner(testDomain(), reader, j, sender)
			if e != nil {
				t.Fatal(e)
			}
			now := time.Now()
			runner.now = func() time.Time { return now }
			runner.validate = func(View) error { return nil }
			if stage == "before-send" {
				fill()
			} else {
				sender.after = fill
			}
			e = runner.Step(context.Background())
			if !errors.Is(e, unix.ENOSPC) {
				t.Fatal("expected real ENOSPC", e)
			}
			if stage == "before-send" {
				if len(sender.calls) != 0 {
					t.Fatal("sent before durable reservation")
				}
				actual, e := os.ReadFile(filepath.Join(dir, "journal.json"))
				if e != nil || string(actual) != string(before) {
					t.Fatal("failed reservation changed journal", e)
				}
			} else if len(sender.calls) != 1 {
				t.Fatal("missing first write")
			}
			release()
			if e = j.Close(); e != nil {
				t.Fatal(e)
			}
			reopened, e := OpenJournal(dir, testDomain())
			if e != nil {
				t.Fatal(e)
			}
			defer reopened.Close()
			s := reopened.Snapshot()
			if stage == "after-send" && (len(s.Records) != 1 || s.Records[0].Class != "unknown" || s.Records[0].InFlight) {
				t.Fatal("lost response-unknown recovery", s)
			}
			retry, e := NewRunner(testDomain(), reader, reopened, sender)
			if e != nil {
				t.Fatal(e)
			}
			sender.after = nil
			now = now.Add(time.Minute)
			retry.now = func() time.Time { return now }
			retry.validate = func(View) error { return nil }
			if e = retry.Step(context.Background()); e != nil {
				t.Fatal(e)
			}
			for _, raw := range sender.calls {
				if raw != 1 {
					t.Fatal("retry changed transaction")
				}
			}
			t.Logf("stage=%s attempts=%d recovered=true no_consensus_writer=true", stage, len(sender.calls))
		})
	}
}
func TestBroadcastMetadataResourceEnvelope(t *testing.T) {
	r, _, sender, now := schedulerFixture(t, 100)
	for i := 0; i < 100; i++ {
		if e := r.Step(context.Background()); e != nil {
			t.Fatal(e)
		}
		*now = now.Add(5 * time.Second)
	}
	runtime.GC()
	var before, current runtime.MemStats
	runtime.ReadMemStats(&before)
	peak := before.HeapAlloc
	for i := 0; i < 300; i++ {
		if e := r.Step(context.Background()); e != nil {
			t.Fatal(e)
		}
		*now = now.Add(5 * time.Second)
		runtime.ReadMemStats(&current)
		if current.HeapAlloc > peak {
			peak = current.HeapAlloc
		}
		if len(r.journal.Snapshot().Records) > 64 {
			t.Fatal("unbounded metadata")
		}
	}
	if peak-before.HeapAlloc > 32<<20 {
		t.Fatalf("metadata heap increment %d exceeds candidate 32 MiB", peak-before.HeapAlloc)
	}
	if len(sender.calls) != 400 {
		t.Fatal("lost scheduled payments")
	}
	t.Log(fmt.Sprintf("metadata_heap_peak_increment_bytes=%d budget_bytes=%d cached_records=%d raw_transactions_stored=0 component_only=true", peak-before.HeapAlloc, 32<<20, len(r.journal.Snapshot().Records)))
}
