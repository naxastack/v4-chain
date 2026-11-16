//go:build linux

package cmd

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestAddressAuditRealENOSPC(t *testing.T) {
	root := os.Getenv("NAXA_T02B_QUOTA")
	if root == "" {
		t.Skip("explicit dedicated tmpfs required")
	}
	var fs syscall.Statfs_t
	if e := syscall.Statfs(root, &fs); e != nil {
		t.Fatal(e)
	}
	capacity := uint64(fs.Blocks) * uint64(fs.Bsize)
	if uint64(fs.Type) != 0x01021994 || capacity > 1<<30 || capacity == 0 || uint64(fs.Bavail)*uint64(fs.Bsize) < capacity-(1<<20) {
		t.Fatal("not an empty <=1GiB tmpfs")
	}
	dir, e := os.MkdirTemp(root, "t02b-enospc-")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(dir)
	target := filepath.Join(dir, "audit")
	e = publishAddressAudit(context.Background(), target, func(w io.Writer) error {
		chunk := make([]byte, 256<<10)
		for n := uint64(0); n <= capacity; n += uint64(len(chunk)) {
			if _, e := w.Write(chunk); e != nil {
				return e
			}
		}
		return errors.New("tmpfs did not enforce its capacity")
	})
	if !errors.Is(e, syscall.ENOSPC) {
		t.Fatal(e)
	}
	if _, e = os.Stat(target); !os.IsNotExist(e) {
		t.Fatal("ENOSPC output published", e)
	}
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) != 0 {
		t.Fatal("temporary file survived", entries, e)
	}
	t.Logf("T02B_REAL_ENOSPC_PASS capacity=%d no_final_file=true temporary_clean=true", capacity)
}
