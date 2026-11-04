package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	validation "naxa.local/tssvalidation"
	"os"
	"time"
)

func runRegtestWith(parent context.Context, args []string, stdout, stderr io.Writer, execute func(context.Context, validation.RegtestOptions) (validation.RegtestReport, error)) int {
	flags := flag.NewFlagSet("regtest", flag.ContinueOnError)
	flags.SetOutput(stderr)
	state := flags.String("state-dir", "", "existing new empty owned directory (0700)")
	bin := flags.String("core-bin", "", "absolute fixed Core binary directory")
	port := flags.Int("rpc-port", 19463, "unused loopback RPC port")
	path := flags.String("report", "", "new public report path")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *state == "" || *bin == "" {
		fmt.Fprintln(stderr, "regtest requires --state-dir and --core-bin")
		return 2
	}
	// Reserve a new report before doing any Core work. Never overwrite evidence.
	output := stdout
	var file *os.File
	if *path != "" {
		var e error
		file, e = os.OpenFile(*path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if e != nil {
			fmt.Fprintln(stderr, "report path must be new and writable")
			return 2
		}
		defer file.Close()
		output = file
	}
	ctx, cancel := context.WithTimeout(parent, 3*time.Minute)
	defer cancel()
	r, e := execute(ctx, validation.RegtestOptions{StateDir: *state, CoreBin: *bin, RPCPort: *port})
	if e == nil && ctx.Err() != nil {
		e = ctx.Err()
	}
	if e != nil {
		switch {
		case ctx.Err() != nil || errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded) || errors.Is(e, validation.ErrResourceBudget) || errors.Is(e, validation.ErrRegtestCleanup):
			fmt.Fprintln(stderr, "regtest cancelled, budget exceeded or cleanup failed")
			return 5
		case errors.Is(e, validation.ErrRegtestConfig):
			fmt.Fprintln(stderr, "invalid isolated regtest environment")
			return 2
		case errors.Is(e, validation.ErrRegtestMath):
			fmt.Fprintln(stderr, "regtest cryptographic validation failed")
			return 3
		default:
			fmt.Fprintln(stderr, "regtest validation failed; no success report published")
			return 4
		}
	}
	if !r.CoreStopped {
		fmt.Fprintln(stderr, "owned Core not stopped")
		return 5
	}
	enc := json.NewEncoder(output)
	enc.SetIndent("", "  ")
	if enc.Encode(r) != nil {
		return 2
	}
	if file != nil && file.Sync() != nil {
		return 2
	}
	return 0
}
