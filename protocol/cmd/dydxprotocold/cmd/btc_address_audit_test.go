package cmd

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestAddressAuditPublication(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "audit.json")
	fail := errors.New("injected export failure")
	if e := publishAddressAudit(context.Background(), target, func(w io.Writer) error { w.Write([]byte("partial")); return fail }); !errors.Is(e, fail) {
		t.Fatal(e)
	}
	if _, e := os.Stat(target); !os.IsNotExist(e) {
		t.Fatal("partial file published", e)
	}
	entries, e := os.ReadDir(dir)
	if e != nil || len(entries) != 0 {
		t.Fatal(entries, e)
	}
	if e = publishAddressAudit(context.Background(), target, func(w io.Writer) error { _, e := w.Write([]byte("complete")); return e }); e != nil {
		t.Fatal(e)
	}
	if e = publishAddressAudit(context.Background(), target, func(io.Writer) error { t.Fatal("existing output exporter invoked"); return nil }); !errors.Is(e, os.ErrExist) {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(target)
	if e != nil || string(raw) != "complete" {
		t.Fatal(string(raw), e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if e = publishAddressAudit(ctx, filepath.Join(dir, "cancelled"), func(io.Writer) error { return nil }); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	symlink := filepath.Join(dir, "link")
	if e = os.Symlink(target, symlink); e != nil {
		t.Fatal(e)
	}
	if e = publishAddressAudit(context.Background(), symlink, func(io.Writer) error { return nil }); !errors.Is(e, os.ErrExist) {
		t.Fatal(e)
	}
}

type failingAuditFile struct {
	auditOutputFile
	syncErr, closeErr error
}

func (f failingAuditFile) Sync() error {
	if f.syncErr != nil {
		return f.syncErr
	}
	return f.auditOutputFile.Sync()
}
func (f failingAuditFile) Close() error { return errors.Join(f.auditOutputFile.Close(), f.closeErr) }
func TestAddressAuditFilesystemFailures(t *testing.T) {
	fail := errors.New("injected filesystem failure")
	for _, stage := range []string{"sync", "close", "link", "directory-sync"} {
		t.Run(stage, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "audit")
			ops := defaultAuditPublicationOps()
			create := ops.create
			ops.create = func(dir string) (auditOutputFile, error) {
				f, e := create(dir)
				if e != nil {
					return nil, e
				}
				wrapped := failingAuditFile{auditOutputFile: f}
				if stage == "sync" {
					wrapped.syncErr = fail
				}
				if stage == "close" {
					wrapped.closeErr = fail
				}
				return wrapped, nil
			}
			if stage == "link" {
				ops.link = func(string, string) error { return fail }
			}
			if stage == "directory-sync" {
				ops.syncDir = func(string) error { return fail }
			}
			e := publishAddressAuditWithOps(context.Background(), target, func(w io.Writer) error { _, e := w.Write([]byte("complete")); return e }, ops)
			if !errors.Is(e, fail) {
				t.Fatal(e)
			}
			_, e = os.Stat(target)
			if stage == "directory-sync" {
				if e != nil {
					t.Fatal("published file lost on uncertain directory sync", e)
				}
			} else if !os.IsNotExist(e) {
				t.Fatal("prepublication failure produced final file", e)
			}
		})
	}
}

func TestAddressAuditSDKHeightMapping(t *testing.T) {
	for _, tc := range []struct{ cli, sdk int64 }{{-1, 0}, {1, 1}, {120, 120}} {
		if got := addressAuditSDKHeight(tc.cli); got != tc.sdk {
			t.Fatalf("CLI height %d mapped to SDK %d, want %d", tc.cli, got, tc.sdk)
		}
	}
}
