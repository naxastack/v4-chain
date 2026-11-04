package store_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
)

func TestPublicOutputIsAtomicAndExclusive(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "owned")
	if e := os.Mkdir(parent, 0700); e != nil {
		t.Fatal(e)
	}
	payload := bytes.Repeat([]byte("public-test-data"), 16384)
	for i := 0; i < 8; i++ {
		path := filepath.Join(parent, string(rune('a'+i)))
		done := make(chan error, 1)
		go func() { done <- store.WritePublicExclusive(path, payload) }()
		deadline := time.Now().Add(5 * time.Second)
		for {
			raw, e := store.ReadPublic(path, len(payload))
			if e == nil {
				if !bytes.Equal(raw, payload) {
					t.Fatal("half-written public output observed")
				}
				break
			}
			if !errors.Is(e, os.ErrNotExist) {
				t.Fatal(e)
			}
			if time.Now().After(deadline) {
				t.Fatal("publication stalled")
			}
			runtime.Gosched()
		}
		if e := <-done; e != nil {
			t.Fatal(e)
		}
		if e := store.WritePublicExclusive(path, []byte("overwrite")); e == nil {
			t.Fatal("public output overwritten")
		}
	}
}
