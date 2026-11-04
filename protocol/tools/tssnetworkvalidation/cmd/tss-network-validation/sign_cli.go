package main

import (
	"context"
	"encoding/json"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	worker "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
	"io"
	"naxa.local/tssnetworkvalidation/internal/runner"
	"os"
	"time"
)

func runSigningWorker(ctx context.Context, home, node, ready string, m manifest.Manifest, root [32]byte, out io.Writer) error {
	w, e := worker.NewSigningWorker(home, node, m, root)
	if e != nil {
		return e
	}
	lifetime, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	result, e := w.Run(lifetime, func(s worker.SigningSummary) error { return savePublic(ready, s) })
	if e != nil {
		return e
	}
	return json.NewEncoder(out).Encode(result)
}

func runSigningCommand(ctx context.Context, args []string, out io.Writer) error {
	f := flags("sign")
	parent := f.String("state-parent", "", "")
	report := f.String("report", "", "")
	n := f.Int("members", 3, "")
	required := f.Int("required-signers", 2, "")
	if e := parse(f, args[1:]); e != nil {
		return e
	}
	if *parent == "" {
		return tss.ErrConfig
	}
	binary, e := os.Executable()
	if e != nil {
		return tss.ErrIO
	}
	lifetime, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	result, e := runner.RunSigningValidation(lifetime, binary, *parent, *n, *required)
	if e != nil {
		return e
	}
	if e = savePublic(*report, result); e != nil {
		return e
	}
	return json.NewEncoder(out).Encode(result)
}
