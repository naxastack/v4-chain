package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	validation "naxa.local/tssvalidation"
)

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("disk write failed") }
func TestCLIContract(t *testing.T) {
	good := func(context.Context) (validation.OfflineReport, error) {
		return validation.OfflineReport{Mode: "offline"}, nil
	}
	for _, args := range [][]string{nil, {"regtest"}, {"offline", "--unknown"}, {"offline", "extra"}} {
		calls := 0
		var out, stderr bytes.Buffer
		code := runWith(context.Background(), args, &out, &stderr, func(ctx context.Context) (validation.OfflineReport, error) { calls++; return good(ctx) })
		if code != 2 || calls != 0 {
			t.Fatal("invalid parameters executed cryptography")
		}
	}
	for _, tc := range []struct {
		err  error
		code int
	}{{errors.New("SENSITIVE_TEST_CANARY"), 3}, {validation.ErrResourceBudget, 5}} {
		var out, stderr bytes.Buffer
		code := runWith(context.Background(), []string{"offline"}, &out, &stderr, func(context.Context) (validation.OfflineReport, error) { return validation.OfflineReport{}, tc.err })
		if code != tc.code || bytes.Contains(stderr.Bytes(), []byte("SENSITIVE_TEST_CANARY")) || out.Len() != 0 {
			t.Fatal("error code or secret output")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if code := runWith(ctx, []string{"offline"}, io.Discard, io.Discard, func(ctx context.Context) (validation.OfflineReport, error) {
		return validation.OfflineReport{}, ctx.Err()
	}); code != 5 {
		t.Fatal("cancel exit")
	}
	if code := runWith(context.Background(), []string{"offline"}, brokenWriter{}, io.Discard, good); code != 2 {
		t.Fatal("write error exit")
	}
	var out, stderr bytes.Buffer
	if code := runWith(context.Background(), []string{"offline"}, &out, &stderr, good); code != 0 || !json.Valid(out.Bytes()) {
		t.Fatal("stdout JSON")
	}
	path := filepath.Join(t.TempDir(), "report.txt")
	if code := runWith(context.Background(), []string{"offline", "--report", path}, io.Discard, io.Discard, good); code != 0 {
		t.Fatal("report create")
	}
	b, e := os.ReadFile(path)
	if e != nil || !json.Valid(b) {
		t.Fatal("report JSON")
	}
	info, e := os.Stat(path)
	if e != nil || info.Mode().Perm() != 0600 {
		t.Fatal("report permissions")
	}
	if code := runWith(context.Background(), []string{"offline", "--report", path}, io.Discard, io.Discard, good); code != 2 {
		t.Fatal("overwrite accepted")
	}
	after, e := os.ReadFile(path)
	if e != nil || !bytes.Equal(b, after) {
		t.Fatal("existing report changed")
	}
}
