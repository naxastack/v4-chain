//go:build linux

package neutrinobackend

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/dydxprotocol/v4-chain/bitcoin-observer/storagebudget"
)

func TestConstructorFailureClosesPartialHeaderStores(t *testing.T) {
	dir := testStateDir(t)
	// The block store opens successfully; the second store fails to open.
	if err := os.Mkdir(filepath.Join(dir, "reg_filter_headers.bin"), 0700); err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 3; attempt++ {
		b, err := NewNeutrinoBackend(NeutrinoConfig{StateDir: dir, QuotaRoot: filepath.Dir(dir), Peers: []string{unusedPeer(t)}})
		if err != nil {
			t.Fatal(err)
		}
		if err = b.Start(context.Background()); err == nil {
			b.Close()
			t.Fatal("injected constructor failure ignored")
		}
		if n := headerDescriptors(t, dir); n != 0 {
			t.Fatal("partial constructor leaked header files", n)
		}
		if neutrinoOwner.Load() {
			t.Fatal("partial constructor retained ownership")
		}
		if err = b.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestKernelFilesystemFullStopsSource(t *testing.T) {
	if os.Getenv("NAXA_BTC_ENOSPC_PROBE") != "1" {
		t.Skip("explicit exclusive-volume fill probe required")
	}
	dir := testStateDir(t)
	root := filepath.Dir(dir)
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() == filepath.Base(dir) {
			continue
		}
		if entry.Name() == "observer.lock" {
			info, e := entry.Info()
			if e == nil && info.Mode().IsRegular() && info.Size() == 0 {
				continue
			}
		}
		t.Fatalf("refusing to fill a volume with other data: %s", entry.Name())
	}
	b, err := NewNeutrinoBackend(NeutrinoConfig{StateDir: dir, QuotaRoot: root, Peers: []string{unusedPeer(t)}})
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(context.Background(), b, DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	fill := filepath.Join(dir, "owned-enospc-probe")
	f, err := os.OpenFile(fill, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		f.Close()
		if e := os.Remove(fill); e != nil {
			t.Error(e)
		}
	}()
	chunk := make([]byte, 1<<20)
	var written int64
	for written <= 1<<30 {
		n, e := f.Write(chunk)
		written += int64(n)
		if e != nil {
			err = e
			break
		}
	}
	if !errors.Is(err, syscall.ENOSPC) {
		t.Fatal("kernel did not enforce filesystem capacity", written, err)
	}
	if _, err = s.Status(context.Background()); !errors.Is(err, storagebudget.ErrBudget) {
		t.Fatal("full source reported success", err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	if n := headerDescriptors(t, dir); n != 0 {
		t.Fatal("full-volume close leaked headers", n)
	}
	t.Logf("kernel ENOSPC after %d owned bytes; source refused reads and joined/closed", written)
}
