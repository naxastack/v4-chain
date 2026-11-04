// Command tss-network-validation is an isolated test tool, not a NAXA sidecar.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	worker "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"naxa.local/tssnetworkvalidation/internal/runner"
)

func reason(err error) string {
	switch {
	case errors.Is(err, tss.ErrReplay):
		return "session_replay"
	case errors.Is(err, tss.ErrConflict):
		return "authenticated_conflict"
	case errors.Is(err, tss.ErrOperationNotImplemented):
		return "operation_not_implemented"
	case errors.Is(err, tss.ErrAuth):
		return "authentication_rejected"
	case errors.Is(err, tss.ErrConfig):
		return "invalid_configuration"
	case errors.Is(err, tss.ErrResource):
		return "resource_limit"
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, tss.ErrIO):
		return "io_failure"
	default:
		return "protocol_failure"
	}
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout)
	stop()
	code := tss.ExitCode(err)
	if err != nil {
		_ = json.NewEncoder(os.Stdout).Encode(struct {
			Status string
			Code   int
			Reason string
		}{"failed", code, reason(err)})
		_, _ = fmt.Fprintf(os.Stderr, "TSS_ERROR code=%d reason=%s\n", code, reason(err))
	}
	os.Exit(code)
}
func flags(name string) *flag.FlagSet {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	return f
}
func parse(f *flag.FlagSet, args []string) error {
	if f.Parse(args) != nil || f.NArg() != 0 {
		return tss.ErrConfig
	}
	return nil
}
func run(ctx context.Context, args []string, out io.Writer) error {
	if len(args) == 0 {
		return tss.ErrConfig
	}
	switch args[0] {
	case "soak":
		return runSoakCommand(ctx, args, out)
	case "init-identity":
		f := flags(args[0])
		home := f.String("home", "", "")
		public := f.String("public-out", "", "")
		if e := parse(f, args[1:]); e != nil {
			return e
		}
		if *home == "" {
			return tss.ErrConfig
		}
		id, e := store.InitIdentity(*home)
		if e != nil {
			return e
		}
		descriptor := id.Descriptor()
		if *public != "" {
			raw, e := json.Marshal(descriptor)
			if e != nil {
				return e
			}
			if e := store.WritePublicExclusive(*public, raw); e != nil {
				return errors.Join(tss.ErrIO, e)
			}
		}
		return json.NewEncoder(out).Encode(descriptor)
	case "worker":
		f := flags(args[0])
		home := f.String("home", "", "")
		plan := f.String("manifest", "", "")
		node := f.String("node-id", "", "")
		ready := f.String("ready-out", "", "")
		auth := f.String("auth-descriptors", "", "")
		rootID := f.String("root-id", "", "")
		epochHistory := f.String("epoch-history", "", "")
		if e := parse(f, args[1:]); e != nil {
			return e
		}
		if *home == "" || *plan == "" || *node == "" {
			return tss.ErrConfig
		}
		raw, e := store.ReadPublic(*plan, manifest.MaxManifestBytes)
		if e != nil {
			return e
		}
		m, e := manifest.Decode(raw)
		if e != nil {
			return e
		}
		if m.Operation == manifest.DKG {
			return runDKGWorker(ctx, *home, *node, *ready, *auth, m, out)
		}
		if m.Operation == manifest.Sign {
			root, e := decode32(*rootID)
			if e != nil {
				return e
			}
			return runSigningWorker(ctx, *home, *node, *ready, m, root, out)
		}
		if m.Operation == manifest.Refresh || m.Operation == manifest.Reshare {
			return runMaintenanceWorker(ctx, *home, *node, *ready, *epochHistory, m, out)
		}
		w, e := worker.NewWorker(*home, *node, m)
		if e != nil {
			return e
		}
		lifetime, cancel := context.WithTimeout(ctx, time.Duration(m.Limits.ProbeMS)*time.Millisecond)
		defer cancel()
		summary, e := w.Run(lifetime, func(s worker.PublicSummary) error {
			if *ready == "" {
				return nil
			}
			raw, e := json.Marshal(s)
			if e != nil {
				return e
			}
			return store.WritePublicExclusive(*ready, raw)
		})
		if e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(summary)
	case "probe":
		f := flags(args[0])
		parent := f.String("state-parent", "", "")
		report := f.String("report", "", "")
		members := f.Int("members", 3, "")
		if e := parse(f, args[1:]); e != nil {
			return e
		}
		if *parent == "" {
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
			h.Close()
		}
		binary, e := os.Executable()
		if e != nil {
			return errors.Join(tss.ErrIO, e)
		}
		lifetime, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		r, e := runner.RunProbe(lifetime, binary, *parent, *members)
		if e != nil {
			return e
		}
		if *report != "" {
			if e := runner.SaveReport(*report, r); e != nil {
				return errors.Join(tss.ErrIO, e)
			}
		}
		return json.NewEncoder(out).Encode(r)
	case "init-dkg", "dkg", "root-status", "root-recover":
		return runDKGCommand(ctx, args, out)
	case "sign":
		return runSigningCommand(ctx, args, out)
	case "regtest":
		return runRegtestCommand(ctx, args, out)
	case "refresh", "reshare":
		return runMaintenanceCommand(ctx, args, out)
	case "epoch-status", "epoch-recover":
		return runEpochCommand(ctx, args, out)
	default:
		return tss.ErrConfig
	}
}
