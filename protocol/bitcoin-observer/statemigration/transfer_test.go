package statemigration

import (
	"bytes"
	"context"
	"errors"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"path/filepath"
	"testing"
)

func testConfig(domain byte) store.Config {
	return store.Config{Domain: [32]byte{domain}, Limits: store.Limits{MaxRecords: 1000, MaxBytes: 8 << 20, MaxValueBytes: 1 << 20, MaxBatchBytes: 4 << 20, MaxBatchOps: 1000}}
}
func TestTransferCancelledBatchResumesWithoutLosingOriginalBytes(t *testing.T) {
	src, e := store.Open(filepath.Join(t.TempDir(), "source"), testConfig(1))
	if e != nil {
		t.Fatal(e)
	}
	defer src.Close()
	if _, e = src.Update(0, func(tx *store.Tx) error {
		for _, key := range []string{"outbox/v1/unknown", "recovery/v1/fence", "scan/v2/progress"} {
			if e := tx.Put([]byte(key), []byte("keep-original")); e != nil {
				return e
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	dst, e := store.Open(filepath.Join(t.TempDir(), "target"), testConfig(2))
	if e != nil {
		t.Fatal(e)
	}
	defer dst.Close()
	stamp, e := Inspect(context.Background(), src)
	if e != nil {
		t.Fatal(e)
	}
	injected := errors.New("cancel after target writes")
	calls := 0
	options := Options{BatchRecords: 1, BeforeCommit: func(*store.Tx) error {
		calls++
		if calls == 2 {
			return injected
		}
		return nil
	}}
	if _, e = Transfer(context.Background(), src, dst, stamp, options); !errors.Is(e, injected) {
		t.Fatal(e)
	}
	if e = EnsureOperational(dst, nil); !errors.Is(e, ErrIncomplete) {
		t.Fatal("unfinished target admitted", e)
	}
	options.BeforeCommit = nil
	state, e := Transfer(context.Background(), src, dst, stamp, options)
	if e != nil || !state.Complete || state.CopiedRecords != 3 {
		t.Fatal(state, e)
	}
	if e = EnsureOperational(dst, &stamp.ID); e != nil {
		t.Fatal(e)
	}
	if e = dst.View(func(v store.View) error {
		for _, key := range []string{"outbox/v1/unknown", "recovery/v1/fence", "scan/v2/progress"} {
			value, e := v.Get([]byte(key))
			if e != nil || string(value) != "keep-original" {
				t.Fatal(key, string(value), e)
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	changed, e := Inspect(context.Background(), src)
	if e != nil || changed != stamp {
		t.Fatal("source changed", changed, e)
	}
}
func TestTransferRejectsNonemptyTargetAndChangedSource(t *testing.T) {
	src, _ := store.Open(filepath.Join(t.TempDir(), "source"), testConfig(1))
	defer src.Close()
	dst, _ := store.Open(filepath.Join(t.TempDir(), "target"), testConfig(2))
	defer dst.Close()
	stamp, e := Inspect(context.Background(), src)
	if e != nil {
		t.Fatal(e)
	}
	dst.Update(0, func(tx *store.Tx) error { return tx.Put([]byte("unrelated"), []byte("x")) })
	if _, e = Transfer(context.Background(), src, dst, stamp, Options{}); e == nil {
		t.Fatal("nonempty target accepted")
	}
	src.Update(0, func(tx *store.Tx) error { return tx.Put([]byte("later"), []byte("x")) })
	empty, _ := store.Open(filepath.Join(t.TempDir(), "empty"), testConfig(2))
	defer empty.Close()
	if _, e = Transfer(context.Background(), src, empty, stamp, Options{}); e == nil {
		t.Fatal("changed source accepted")
	}
}

func TestTransferLargeSingleValueAndChangedOwner(t *testing.T) {
	cfg := testConfig(1)
	cfg.Limits.MaxValueBytes = 8 << 20
	cfg.Limits.MaxBytes = 32 << 20
	cfg.Limits.MaxBatchBytes = 16 << 20
	source, e := store.Open(filepath.Join(t.TempDir(), "source"), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer source.Close()
	value := bytes.Repeat([]byte{19}, 8<<20)
	if _, e = source.Update(0, func(tx *store.Tx) error { return tx.Put([]byte("history/v1/large"), value) }); e != nil {
		t.Fatal(e)
	}
	cfg.Domain = [32]byte{2}
	target, e := store.Open(filepath.Join(t.TempDir(), "target"), cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer target.Close()
	stamp, e := Inspect(context.Background(), source)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Prepare(context.Background(), target, stamp, [32]byte{3}); e != nil {
		t.Fatal(e)
	}
	if _, e = Transfer(context.Background(), source, target, stamp, Options{Context: [32]byte{4}}); e == nil {
		t.Fatal("changed migration owner accepted")
	}
	completed, e := Transfer(context.Background(), source, target, stamp, Options{Context: [32]byte{3}})
	if e != nil || !completed.Complete {
		t.Fatal(completed, e)
	}
	target.View(func(v store.View) error {
		copied, e := v.Get([]byte("history/v1/large"))
		if e != nil || !bytes.Equal(copied, value) {
			t.Fatal("large single value changed", e)
		}
		return nil
	})
}

func TestTransferRealContextCancellationPreservesSourceAndResumes(t *testing.T) {
	src, e := store.Open(filepath.Join(t.TempDir(), "source"), testConfig(1))
	if e != nil {
		t.Fatal(e)
	}
	defer src.Close()
	if _, e = src.Update(0, func(tx *store.Tx) error {
		for _, key := range []string{"outbox/v1/unknown", "recovery/v1/fence", "scan/v2/progress"} {
			if e := tx.Put([]byte(key), []byte("keep-original")); e != nil {
				return e
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	dst, e := store.Open(filepath.Join(t.TempDir(), "target"), testConfig(2))
	if e != nil {
		t.Fatal(e)
	}
	defer dst.Close()
	stamp, e := Inspect(context.Background(), src)
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	options := Options{BatchRecords: 1, BeforeCommit: func(*store.Tx) error {
		calls++
		if calls == 1 {
			cancel()
		}
		return nil
	}}
	if _, e = Transfer(ctx, src, dst, stamp, options); !errors.Is(e, context.Canceled) {
		t.Fatal("real cancellation not propagated", e)
	}
	if calls != 1 {
		t.Fatal("copy continued after cancellation", calls)
	}
	if e = EnsureOperational(dst, nil); !errors.Is(e, ErrIncomplete) {
		t.Fatal("unfinished target admitted", e)
	}
	options.BeforeCommit = nil
	state, e := Transfer(context.Background(), src, dst, stamp, options)
	if e != nil || !state.Complete || state.CopiedRecords != 3 {
		t.Fatal(state, e)
	}
	if e = EnsureOperational(dst, &stamp.ID); e != nil {
		t.Fatal(e)
	}
	if e = dst.View(func(v store.View) error {
		for _, key := range []string{"outbox/v1/unknown", "recovery/v1/fence", "scan/v2/progress"} {
			value, e := v.Get([]byte(key))
			if e != nil || string(value) != "keep-original" {
				t.Fatal(key, string(value), e)
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	changed, e := Inspect(context.Background(), src)
	if e != nil || changed != stamp {
		t.Fatal("source changed", changed, e)
	}
}
