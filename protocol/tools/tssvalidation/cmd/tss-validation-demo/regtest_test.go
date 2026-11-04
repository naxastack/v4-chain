package main

import (
	"bytes"
	"context"
	"errors"
	validation "naxa.local/tssvalidation"
	"os"
	"path/filepath"
	"testing"
)

func TestRegtestCLIContract(t *testing.T) {
	args := []string{"--state-dir", "/owned", "--core-bin", "/tools"}
	calls := 0
	execute := func(context.Context, validation.RegtestOptions) (validation.RegtestReport, error) {
		calls++
		return validation.RegtestReport{CoreStopped: true}, nil
	}
	var out, stderr bytes.Buffer
	canceled, stop := context.WithCancel(context.Background())
	stop()
	if code := runRegtestWith(canceled, args, &out, &stderr, execute); code != 5 {
		t.Fatal("cancelled success published")
	}
	calls = 0
	out.Reset()
	stderr.Reset()
	if code := runRegtestWith(context.Background(), nil, &out, &stderr, execute); code != 2 || calls != 0 {
		t.Fatal("missing args executed")
	}
	for _, tc := range []struct {
		err  error
		code int
	}{{validation.ErrRegtestConfig, 2}, {validation.ErrRegtestMath, 3}, {validation.ErrCoreRPC, 4}, {validation.ErrRegtest, 4}, {validation.ErrResourceBudget, 5}, {validation.ErrRegtestCleanup, 5}, {context.Canceled, 5}, {errors.New("secret-canary"), 4}} {
		stderr.Reset()
		out.Reset()
		code := runRegtestWith(context.Background(), args, &out, &stderr, func(context.Context, validation.RegtestOptions) (validation.RegtestReport, error) {
			return validation.RegtestReport{}, tc.err
		})
		if code != tc.code || bytes.Contains(stderr.Bytes(), []byte("secret-canary")) || out.Len() != 0 {
			t.Fatal("error class or disclosure")
		}
	}
	path := filepath.Join(t.TempDir(), "report.txt")
	with := append(append([]string{}, args...), "--report", path)
	if code := runRegtestWith(context.Background(), with, &out, &stderr, execute); code != 0 {
		t.Fatal("report")
	}
	st, e := os.Stat(path)
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatal("permission")
	}
	before, _ := os.ReadFile(path)
	n := calls
	if code := runRegtestWith(context.Background(), with, &out, &stderr, execute); code != 2 || calls != n {
		t.Fatal("existing report ran Core")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("overwritten report")
	}
}
