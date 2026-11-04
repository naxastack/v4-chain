package headerfs

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

type failingSyncFile struct {
	File
	closes int
}

var errSyncProbe = errors.New("injected sync failure")

func (f *failingSyncFile) Sync() error  { return errSyncProbe }
func (f *failingSyncFile) Close() error { f.closes++; return f.File.Close() }

func TestNaxaCloseStillClosesOnSyncFailure(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "owned.bin"))
	if err != nil {
		t.Fatal(err)
	}
	wrapped := &failingSyncFile{File: f}
	h := &headerStore{headerFile: &headerFile{file: wrapped}}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := h.Close(); !errors.Is(err, errSyncProbe) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if wrapped.closes != 1 {
		t.Fatal("underlying close must run once even when sync fails", wrapped.closes)
	}
}
