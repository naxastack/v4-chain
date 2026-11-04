package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"naxa.local/tssnetworkvalidation/internal/runner"
)

func runSoakCommand(ctx context.Context, args []string, out io.Writer) error {
	f := flags("soak")
	parent := f.String("state-parent", "", "")
	duration := f.Duration("duration", 30*time.Minute, "")
	minimum := f.Int("min-sessions", 100, "")
	reportPath := f.String("report", "", "")
	if e := parse(f, args[1:]); e != nil {
		return e
	}
	if *parent == "" || *reportPath == "" {
		return tss.ErrConfig
	}
	if _, e := os.Lstat(*reportPath); !errors.Is(e, os.ErrNotExist) {
		return tss.ErrConfig
	}
	h, e := store.OpenHome(filepath.Dir(*reportPath), false)
	if e != nil {
		return e
	}
	if e = h.Close(); e != nil {
		return e
	}
	binary, e := os.Executable()
	if e != nil {
		return tss.ErrIO
	}
	r, e := runner.RunSoakValidation(ctx, binary, runner.SoakOptions{StateParent: *parent, Duration: *duration, MinSessions: *minimum})
	if r.StateRoot != "" {
		e = errors.Join(e, savePublic(*reportPath, r))
	}
	if e != nil {
		return e
	}
	return json.NewEncoder(out).Encode(r)
}
