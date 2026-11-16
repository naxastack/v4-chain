package store

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
)

func config() Config {
	return Config{Domain: [32]byte{1}, Limits: Limits{MaxRecords: 100, MaxBytes: 1 << 20, MaxValueBytes: 1 << 16, MaxBatchBytes: 1 << 18, MaxBatchOps: 100}}
}
func openTest(t *testing.T, p string) *Store {
	t.Helper()
	s, e := Open(p, config())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}
func putFacts(tx *Tx) error {
	for _, k := range []string{"block/0", "assembly/0", "checkpoint"} {
		if e := tx.Put([]byte(k), []byte("same-batch")); e != nil {
			return e
		}
	}
	return nil
}
func check(t *testing.T, s *Store, rev uint64, present bool) {
	t.Helper()
	e := s.View(func(v View) error {
		if v.Revision != rev {
			t.Fatalf("revision %d != %d", v.Revision, rev)
		}
		for _, k := range []string{"block/0", "assembly/0", "checkpoint"} {
			b, e := v.Get([]byte(k))
			if e != nil {
				return e
			}
			if (b != nil) != present {
				t.Fatalf("partial transaction: %s %q", k, b)
			}
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
}

func TestAtomicReopenAndCopiedValues(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db")
	s := openTest(t, p)
	if _, e := s.Update(0, putFacts); e != nil {
		t.Fatal(e)
	}
	check(t, s, 1, true)
	_ = s.View(func(v View) error { b, _ := v.Get([]byte("checkpoint")); b[0] = 'X'; return nil })
	_ = s.View(func(v View) error {
		b, _ := v.Get([]byte("checkpoint"))
		if string(b) != "same-batch" {
			t.Fatal("aliased value")
		}
		return nil
	})
	if e := s.Close(); e != nil {
		t.Fatal(e)
	}
	s = openTest(t, p)
	check(t, s, 1, true)
}
func TestCallbackFailureAndStaleRevisionDoNotCommit(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "db"))
	failure := errors.New("stage failure")
	_, e := s.Update(0, func(tx *Tx) error { _ = putFacts(tx); return failure })
	if !errors.Is(e, failure) {
		t.Fatal(e)
	}
	check(t, s, 0, false)
	_, e = s.Update(0, putFacts)
	if e != nil {
		t.Fatal(e)
	}
	_, e = s.Update(0, func(*Tx) error { t.Fatal("stale callback ran"); return nil })
	if !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	check(t, s, 1, true)
}
func TestIgnoredBudgetFailureIsSticky(t *testing.T) {
	c := config()
	c.Limits.MaxRecords = 2
	p := filepath.Join(t.TempDir(), "db")
	s, e := Open(p, c)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	_, e = s.Update(0, func(tx *Tx) error { _ = putFacts(tx); return nil })
	if !errors.Is(e, ErrBudget) {
		t.Fatal(e)
	}
	check(t, s, 0, false)
}
func TestReplaceDeleteAccountingAndRecoveryAudit(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db")
	s := openTest(t, p)
	_, e := s.Update(0, func(tx *Tx) error { return tx.Put([]byte("key"), []byte("abc")) })
	if e != nil {
		t.Fatal(e)
	}
	_, e = s.Update(1, func(tx *Tx) error {
		if e := tx.Put([]byte("key"), []byte("a")); e != nil {
			return e
		}
		return tx.Delete([]byte("key"))
	})
	if e != nil {
		t.Fatal(e)
	}
	_ = s.View(func(v View) error {
		if v.Records != 0 || v.Bytes != 0 {
			t.Fatal(v)
		}
		return nil
	})
	_ = s.Close()
	s = openTest(t, p)
	_ = s.View(func(v View) error {
		if v.Records != 0 || v.Bytes != 0 || v.Revision != 2 {
			t.Fatal(v)
		}
		return nil
	})
}

type faultDB struct {
	*leveldb.Store
	after bool
}

func (f *faultDB) Update(fn func(kv.Writer) error) error {
	if e := f.Store.Update(fn); e != nil {
		return e
	}
	if f.after {
		return errors.New("uncertain sync result")
	}
	return nil
}
func TestUncertainCommitPoisonsUntilAuditedReopen(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db")
	d, e := leveldb.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	f := &faultDB{Store: d}
	s, e := newStore(f, config())
	if e != nil {
		t.Fatal(e)
	}
	f.after = true
	_, e = s.Update(0, putFacts)
	if !errors.Is(e, ErrUncertain) {
		t.Fatal(e)
	}
	if e = s.View(func(View) error { t.Fatal("poisoned read allowed"); return nil }); !errors.Is(e, ErrUncertain) {
		t.Fatal(e)
	}
	if _, e = s.Update(0, putFacts); !errors.Is(e, ErrUncertain) {
		t.Fatal(e)
	}
	_ = s.Close()
	s = openTest(t, p)
	check(t, s, 1, true)
}
func TestWrongDomainDoesNotRebindAndUnknownStateIsRejected(t *testing.T) {
	p := filepath.Join(t.TempDir(), "db")
	s := openTest(t, p)
	_, _ = s.Update(0, putFacts)
	_ = s.Close()
	c := config()
	c.Domain[0] = 2
	if bad, e := Open(p, c); !errors.Is(e, ErrConfig) {
		if bad != nil {
			bad.Close()
		}
		t.Fatal("binding mismatch must not be reported as corruption", e)
	}
	s = openTest(t, p)
	check(t, s, 1, true)
	_ = s.Close()
	d, e := leveldb.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	_ = d.Update(func(w kv.Writer) error { return w.Put([]byte("unknown"), []byte("x")) })
	_ = d.Close()
	if bad, e := Open(p, config()); !errors.Is(e, ErrCorrupt) {
		if bad != nil {
			bad.Close()
		}
		t.Fatal(e)
	}
}
func TestRealProcessStopsBeforeAndAfterSync(t *testing.T) {
	if os.Getenv("NAXA_T02_CHILD") != "" {
		s, e := Open(os.Getenv("NAXA_T02_DB"), config())
		if e != nil {
			os.Exit(90)
		}
		if os.Getenv("NAXA_T02_CHILD") == "before" {
			_, _ = s.Update(0, func(tx *Tx) error { _ = putFacts(tx); os.Exit(24); return nil })
		}
		if _, e = s.Update(0, putFacts); e != nil {
			os.Exit(91)
		}
		os.Exit(23)
	}
	for _, phase := range []string{"before", "after"} {
		t.Run(phase, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "db")
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestRealProcessStopsBeforeAndAfterSync$")
			cmd.Env = append(os.Environ(), "NAXA_T02_CHILD="+phase, "NAXA_T02_DB="+p)
			e := cmd.Run()
			exit, ok := e.(*exec.ExitError)
			want := 23
			if phase == "before" {
				want = 24
			}
			if !ok || exit.ExitCode() != want {
				t.Fatal("unexpected child termination", e)
			}
			s := openTest(t, p)
			if phase == "before" {
				check(t, s, 0, false)
			} else {
				check(t, s, 1, true)
			}
		})
	}
}

func TestConcurrentWritersUseOneRevision(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "db"))
	var wg sync.WaitGroup
	var committed atomic.Int32
	for n := 0; n < 16; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, e := s.Update(0, putFacts)
			if e == nil {
				committed.Add(1)
			} else if !errors.Is(e, ErrConflict) {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	if committed.Load() != 1 {
		t.Fatal(committed.Load())
	}
	check(t, s, 1, true)
}
func TestSnapshotDoesNotMixConcurrentCommit(t *testing.T) {
	s := openTest(t, filepath.Join(t.TempDir(), "db"))
	_, _ = s.Update(0, putFacts)
	reading, release, readDone := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		readDone <- s.View(func(v View) error {
			a, _ := v.Get([]byte("checkpoint"))
			close(reading)
			<-release
			b, _ := v.Get([]byte("checkpoint"))
			if v.Revision != 1 || string(a) != string(b) {
				return errors.New("mixed snapshot")
			}
			return nil
		})
	}()
	<-reading
	writeDone := make(chan error, 1)
	go func() {
		_, e := s.Update(1, func(tx *Tx) error { return tx.Put([]byte("checkpoint"), []byte("new")) })
		writeDone <- e
	}()
	select {
	case e := <-writeDone:
		t.Fatal("writer crossed snapshot", e)
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	if e := <-readDone; e != nil {
		t.Fatal(e)
	}
	if e := <-writeDone; e != nil {
		t.Fatal(e)
	}
	_ = s.View(func(v View) error {
		b, _ := v.Get([]byte("checkpoint"))
		if v.Revision != 2 || string(b) != "new" {
			t.Fatal(v, string(b))
		}
		return nil
	})
}
