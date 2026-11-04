package leveldb

import (
	"errors"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
)

func TestTransactionReadYourWritesAndRollback(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	key := []byte("prefix/key")
	value := []byte("before")
	if e = s.Update(func(w kv.Writer) error { return w.Put(key, value) }); e != nil {
		t.Fatal(e)
	}
	injected := errors.New("abort")
	if e = s.Update(func(w kv.Writer) error {
		if e := w.Put(key, []byte("after")); e != nil {
			return e
		}
		v, e := w.Get(key)
		if e != nil || string(v) != "after" {
			t.Fatal("cannot read staged put")
		}
		v[0] = '!'
		v, e = w.Get(key)
		if e != nil || string(v) != "after" {
			t.Fatal("caller mutated staged value")
		}
		if e = w.Delete(key); e != nil {
			return e
		}
		v, e = w.Get(key)
		if e != nil || v != nil {
			t.Fatal("cannot read staged delete")
		}
		return injected
	}); !errors.Is(e, injected) {
		t.Fatal(e)
	}
	if e = s.View(func(r kv.Reader) error {
		v, e := r.Get(key)
		if e != nil || string(v) != "before" {
			t.Fatal("aborted transaction persisted")
		}
		count := 0
		err := r.ForEach([]byte("prefix/"), func(k, v []byte) error { count++; return nil })
		if err != nil || count != 1 {
			t.Fatal("prefix iteration")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if e = s.Update(func(w kv.Writer) error { return w.Put(key, nil) }); e == nil {
		t.Fatal("accepted empty value")
	}
}
func TestExclusiveLockAndClosedStore(t *testing.T) {
	path := t.TempDir()
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if other, e := Open(path); e == nil {
		other.Close()
		t.Fatal("second writer opened locked store")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	if e = s.View(func(kv.Reader) error { t.Fatal("entered closed store"); return nil }); e == nil {
		t.Fatal("closed view succeeded")
	}
	if e = s.Update(func(kv.Writer) error { t.Fatal("entered closed store"); return nil }); e == nil {
		t.Fatal("closed update succeeded")
	}
}
