package leveldb

import (
	"bytes"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"testing"
)

func TestSeekLEVersionBoundaryAndOwnedValues(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	err = s.Update(func(w kv.Writer) error {
		if _, ok := w.(kv.OrderedReader); ok {
			t.Fatal("writer exposed snapshot-only seek")
		}
		for _, k := range []string{"a/01", "a/03", "a/09", "b/01"} {
			if e := w.Put([]byte(k), []byte(k)); e != nil {
				return e
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	err = s.View(func(r kv.Reader) error {
		seeker, ok := r.(kv.OrderedReader)
		if !ok {
			t.Fatal("missing ordered reader")
		}
		for _, c := range []struct{ prefix, upper, want string }{{"a/", "a/00", ""}, {"a/", "a/03", "a/03"}, {"a/", "a/08", "a/03"}, {"a/", "z", "a/09"}, {"c/", "z", ""}, {"a/", "a", ""}} {
			k, v, e := seeker.SeekLE([]byte(c.prefix), []byte(c.upper))
			if e != nil {
				return e
			}
			if string(k) != c.want || string(v) != c.want {
				t.Fatalf("%+v: %q %q", c, k, v)
			}
			if len(k) > 0 {
				k[0] = '!'
				v[0] = '!'
				k, v, e = seeker.SeekLE([]byte(c.prefix), []byte(c.upper))
				if e != nil {
					return e
				}
				if !bytes.Equal(k, v) || string(k) != c.want {
					t.Fatal("aliased iterator memory")
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
