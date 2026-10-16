package btcstoragevalidation

import (
	"errors"
	"os"
	"os/exec"
	"testing"

	"github.com/syndtr/goleveldb/leveldb"
	"github.com/syndtr/goleveldb/leveldb/opt"
)

// These are compatibility fixtures, not the production scanner schema.
var fixtureKeys = []string{"block/hash", "event/outpoint", "outbox/item", "job/next"}

func openDB(t *testing.T, path string) *leveldb.DB {
	t.Helper()
	db, err := leveldb.OpenFile(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func batch(value string) *leveldb.Batch {
	b := new(leveldb.Batch)
	for _, key := range fixtureKeys {
		b.Put([]byte(key), []byte(value))
	}
	return b
}

type reader interface {
	Get([]byte, *opt.ReadOptions) ([]byte, error)
}

func assertState(t *testing.T, r reader, want string) {
	t.Helper()
	for _, key := range fixtureKeys {
		got, err := r.Get([]byte(key), nil)
		if err != nil || string(got) != want {
			t.Fatalf("%s: got %q, err %v; want %q", key, got, err, want)
		}
	}
}

func write(t *testing.T, db *leveldb.DB, value string) {
	t.Helper()
	if err := db.Write(batch(value), &opt.WriteOptions{Sync: true}); err != nil {
		t.Fatal(err)
	}
}

func TestBatchSnapshotAndReopen(t *testing.T) {
	path := t.TempDir()
	db := openDB(t, path)
	t.Cleanup(func() { _ = db.Close() })
	write(t, db, "old")
	snapshot, err := db.GetSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	write(t, db, "new")
	assertState(t, snapshot, "old")
	assertState(t, db, "new")
	snapshot.Release()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened := openDB(t, path)
	defer reopened.Close()
	assertState(t, reopened, "new")
}

func TestAbruptProcessExit(t *testing.T) {
	for _, point := range []string{"before-write", "after-sync"} {
		t.Run(point, func(t *testing.T) {
			path := t.TempDir()
			db := openDB(t, path)
			write(t, db, "old")
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestCrashHelper$")
			cmd.Env = append(os.Environ(), "BTC_STORAGE_HELPER="+point, "BTC_STORAGE_PATH="+path)
			output, err := cmd.CombinedOutput()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 17 {
				t.Fatalf("helper: %v, output %s", err, output)
			}
			reopened := openDB(t, path)
			defer reopened.Close()
			want := "old"
			if point == "after-sync" {
				want = "new"
			}
			assertState(t, reopened, want)
		})
	}
}

func TestCrashHelper(t *testing.T) {
	point := os.Getenv("BTC_STORAGE_HELPER")
	if point == "" {
		t.Skip("subprocess-only fixture")
	}
	if point != "before-write" && point != "after-sync" {
		t.Fatal("unknown fault point")
	}
	db := openDB(t, os.Getenv("BTC_STORAGE_PATH"))
	if point == "after-sync" {
		write(t, db, "new")
	}
	// Intentionally bypass Close and all deferred cleanup, retaining the WAL.
	os.Exit(17)
}

func TestRejectedWriteDoesNotAdvanceCheckpoint(t *testing.T) {
	path := t.TempDir()
	db := openDB(t, path)
	write(t, db, "old")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := db.Write(batch("new"), &opt.WriteOptions{Sync: true}); !errors.Is(err, leveldb.ErrClosed) {
		t.Fatalf("got %v; want ErrClosed", err)
	}
	reopened := openDB(t, path)
	defer reopened.Close()
	assertState(t, reopened, "old")
}
