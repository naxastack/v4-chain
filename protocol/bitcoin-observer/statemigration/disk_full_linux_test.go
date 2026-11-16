//go:build linux

package statemigration

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/storagebudget"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// Explicitly opt in only on an EMPTY, already-mounted <=1 GiB filesystem.
// Never fill the root filesystem or a volume currently used by node fixtures.
func TestTransferActualENOSPCOnLimitedFilesystem(t *testing.T) {
	root := os.Getenv("NAXA_BTC_MIGRATION_QUOTA_ROOT")
	if os.Getenv("NAXA_BTC_MIGRATION_DISK_FULL") != "1" || root == "" {
		t.Skip("explicit exclusive limited-volume admission required")
	}
	if e := storagebudget.Check(root, 1<<30, 64<<20); e != nil {
		t.Fatal(e)
	}
	entries, e := os.ReadDir(root)
	if e != nil || len(entries) != 0 {
		t.Fatal("limited volume must be empty and exclusive", len(entries), e)
	}
	work, e := os.MkdirTemp(root, "d19-t02-enospc-")
	if e != nil {
		t.Fatal(e)
	}
	if filepath.Dir(work) != root {
		t.Fatal("unsafe fixture path")
	}
	defer func() {
		if !t.Failed() {
			if e := os.RemoveAll(work); e != nil {
				t.Error(e)
			}
		} else {
			t.Log("retained owned fixture", work)
		}
	}()
	src, e := store.Open(filepath.Join(work, "source"), testConfig(1))
	if e != nil {
		t.Fatal(e)
	}
	defer src.Close()
	if _, e = src.Update(0, func(tx *store.Tx) error {
		for i := 0; i < 4; i++ {
			if e := tx.Put([]byte(fmt.Sprintf("material/%d", i)), bytes.Repeat([]byte{byte(i + 1)}, 128<<10)); e != nil {
				return e
			}
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	stamp, e := Inspect(context.Background(), src)
	if e != nil {
		t.Fatal(e)
	}
	target := filepath.Join(work, "target")
	dst, e := store.Open(target, testConfig(2))
	if e != nil {
		t.Fatal(e)
	}
	ballast := filepath.Join(work, "ballast")
	defer os.Remove(ballast) // Always release capacity, including failure paths.
	filled := false
	_, e = Transfer(context.Background(), src, dst, stamp, Options{BatchRecords: 1, BeforeCommit: func(*store.Tx) error {
		if filled {
			return nil
		}
		filled = true
		f, e := os.OpenFile(ballast, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return e
		}
		chunk := make([]byte, 8<<20)
		var written int64
		for {
			n, e := f.Write(chunk)
			written += int64(n)
			if e != nil {
				closeErr := f.Close()
				if !errors.Is(e, syscall.ENOSPC) {
					return e
				}
				if closeErr != nil {
					return closeErr
				}
				t.Logf("kernel ballast ENOSPC after %d bytes", written)
				return nil
			}
		}
	}})
	if !filled || e == nil || (!errors.Is(e, syscall.ENOSPC) && !strings.Contains(e.Error(), "no space left on device")) {
		t.Errorf("target write did not report actual ENOSPC: %v", e)
	}
	if e := os.Remove(ballast); e != nil {
		t.Fatal(e)
	}
	if closeErr := dst.Close(); closeErr != nil {
		t.Log("failed target close", closeErr)
	}
	unchanged, e := Inspect(context.Background(), src)
	if e != nil || unchanged != stamp {
		t.Fatal("source changed after kernel ENOSPC", e)
	}
	dst, e = store.Open(target, testConfig(2))
	if e != nil {
		t.Fatal(e)
	}
	defer dst.Close()
	if e = EnsureOperational(dst, nil); !errors.Is(e, ErrIncomplete) {
		t.Fatal("failed target became operational", e)
	}
	result, e := Transfer(context.Background(), src, dst, stamp, Options{BatchRecords: 1})
	if e != nil || !result.Complete || result.CopiedRecords != 4 {
		t.Fatal("resume after genuine ENOSPC failed", result, e)
	}
	if e = EnsureOperational(dst, &stamp.ID); e != nil {
		t.Fatal(e)
	}
	t.Log("ACTUAL_ENOSPC_PASS source unchanged; incomplete target rejected; same-source resume complete")
}
