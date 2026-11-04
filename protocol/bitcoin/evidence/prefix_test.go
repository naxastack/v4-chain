package evidence

import (
	"bytes"
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	"path/filepath"
	"testing"
)

func TestAtomicPrefixReadIncludesWritesDeletesAndOwnedBytes(t *testing.T) {
	db, e := leveldb.Open(filepath.Join(t.TempDir(), "db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = db.Update(func(w kv.Writer) error {
		for _, k := range []string{"p/a", "p/c", "p/e"} {
			if e := w.Put([]byte(k), []byte{1}); e != nil {
				return e
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if e = db.Update(func(w kv.Writer) error {
		if e := w.Delete([]byte("p/a")); e != nil {
			return e
		}
		for _, k := range []string{"p/b", "p/c", "p/f", "other"} {
			if e := w.Put([]byte(k), []byte{2}); e != nil {
				return e
			}
		}
		r := w.(kv.Reader)
		var keys []string
		if e := r.ForEach([]byte("p/"), func(k, v []byte) error { keys = append(keys, string(k)); v[0] = 99; return nil }); e != nil {
			return e
		}
		want := []string{"p/b", "p/c", "p/e", "p/f"}
		if len(keys) != len(want) {
			t.Fatal(keys)
		}
		for i, k := range want {
			if keys[i] != k {
				t.Fatal(keys)
			}
		}
		v, e := w.Get([]byte("p/c"))
		if e != nil {
			return e
		}
		if !bytes.Equal(v, []byte{2}) {
			t.Fatal("iterator leaked bytes")
		}
		stop := errors.New("stop")
		if e := r.ForEach([]byte("p/"), func(_, _ []byte) error { return stop }); !errors.Is(e, stop) {
			t.Fatal(e)
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
}
