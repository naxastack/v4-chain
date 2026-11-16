//go:build linux

package authorization

import (
	"bytes"
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// This test only fills an explicitly admitted EMPTY <=1 GiB tmpfs. It never
// fills the root filesystem or runs alongside a node/source fixture.
func TestSigningStorageActualENOSPC(t *testing.T) {
	if os.Getenv("NAXA_D19_T04_ENOSPC") != "1" {
		t.Skip("explicit empty quota admission required")
	}
	root := os.Getenv("NAXA_P2P_QUOTA_ROOT")
	if !filepath.IsAbs(root) || filepath.Clean(root) != root {
		t.Fatal("absolute quota required")
	}
	st, e := os.Lstat(root)
	if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		t.Fatal("invalid quota", e)
	}
	var fs syscall.Statfs_t
	if e = syscall.Statfs(root, &fs); e != nil {
		t.Fatal(e)
	}
	size := fs.Blocks * uint64(fs.Bsize)
	if uint64(fs.Type) != 0x01021994 || size == 0 || size > 1<<30 {
		t.Fatal("dedicated <=1GiB tmpfs required")
	}
	entries, e := os.ReadDir(root)
	if e != nil || len(entries) != 0 {
		t.Fatal("quota must be empty before fill", e)
	}
	dir, e := os.MkdirTemp(root, "d19-t04-storage-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(dir)
	original := filepath.Join(dir, "existing.public")
	if e = store.WritePublicExclusive(original, []byte("retained-public-result")); e != nil {
		t.Fatal(e)
	}
	fill := filepath.Join(dir, "owned-fill")
	f, e := os.OpenFile(fill, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	buffer := bytes.Repeat([]byte{0x73}, 1<<20)
	var written uint64
	for {
		n, e := f.Write(buffer)
		written += uint64(n)
		if e != nil {
			if !errors.Is(e, syscall.ENOSPC) {
				f.Close()
				t.Fatal("expected ENOSPC", e)
			}
			break
		}
		if written > size {
			f.Close()
			t.Fatal("quota was not enforced")
		}
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	failed := filepath.Join(dir, "new-signed-result.public")
	e = store.WritePublicExclusive(failed, make([]byte, 8192))
	if !errors.Is(e, syscall.ENOSPC) {
		t.Fatal("signed result did not fail closed on ENOSPC", e)
	}
	if _, e = os.Lstat(failed); !errors.Is(e, os.ErrNotExist) {
		t.Fatal("partial signature result published", e)
	}
	if w, e := OpenWatermark(dir, "chain", [32]byte{1}); e == nil {
		w.Close()
		t.Fatal("new signing trust store succeeded on full volume")
	}
	old, e := store.ReadPublic(original, 64)
	if e != nil || !bytes.Equal(old, []byte("retained-public-result")) {
		t.Fatal("existing result damaged", e)
	}
	if e = os.Remove(fill); e != nil {
		t.Fatal(e)
	}
	if e = store.WritePublicExclusive(failed, []byte("recovered-public-result")); e != nil {
		t.Fatal("storage did not recover", e)
	}
	t.Logf("T04_ENOSPC_PASS quota_bytes=%d filled_bytes=%d partial_publish=false prior_result_retained=true recovery=true", size, written)
}
