package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"naxa.local/tssnetworkvalidation/internal/runner"
)

func runRegtestCommand(ctx context.Context, args []string, out io.Writer) error {
	f := flags("regtest")
	allow := f.Bool("allow-regtest", false, "")
	parent := f.String("state-parent", "", "")
	core := f.String("core-bin", "", "")
	port := f.Int("rpc-port", 19463, "")
	report := f.String("report", "", "")
	if e := parse(f, args[1:]); e != nil {
		return e
	}
	if !*allow || *parent == "" || *core == "" {
		return tss.ErrConfig
	}
	if *report != "" {
		if _, e := os.Lstat(*report); !errors.Is(e, os.ErrNotExist) {
			return tss.ErrConfig
		}
		h, e := store.OpenHome(filepath.Dir(*report), false)
		if e != nil {
			return e
		}
		if e = h.Close(); e != nil {
			return e
		}
	}
	binary, e := os.Executable()
	if e != nil {
		return tss.ErrIO
	}
	r, e := runner.RunNetworkRegtest(ctx, binary, runner.NetworkRegtestOptions{StateParent: *parent, CoreBin: *core, RPCPort: *port, AllowRegtest: *allow})
	if e != nil {
		if r.StateRoot != "" {
			e = errors.Join(e, savePublic(*report, r))
		}
		return e
	}
	if e = savePublic(*report, r); e != nil {
		return e
	}
	return json.NewEncoder(out).Encode(r)
}
