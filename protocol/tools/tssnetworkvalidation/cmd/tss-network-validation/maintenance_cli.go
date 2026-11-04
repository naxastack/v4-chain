package main

import (
	"context"
	"encoding/json"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	worker "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"io"
	"naxa.local/tssnetworkvalidation/internal/runner"
	"os"
	"time"
)

func runMaintenanceWorker(ctx context.Context, home, node, ready, historyFile string, m manifest.Manifest, out io.Writer) error {
	raw, e := store.ReadPublic(historyFile, maintenance.MaxHistoryBytes)
	if e != nil {
		return e
	}
	var h maintenance.History
	if e = maintenance.Decode(raw, &h, maintenance.MaxHistoryBytes); e != nil {
		return e
	}
	w, e := worker.NewMaintenanceWorker(home, node, m, h)
	if e != nil {
		return e
	}
	lifetime, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	r, e := w.Run(lifetime, func(s worker.MaintenanceSummary) error { return savePublic(ready, s) })
	if e != nil {
		return e
	}
	return json.NewEncoder(out).Encode(r)
}

func runEpochCommand(ctx context.Context, args []string, out io.Writer) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	f := flags(args[0])
	home := f.String("home", "", "")
	rootText := f.String("root-id", "", "")
	certificate := f.String("certificate", "", "")
	if e := parse(f, args[1:]); e != nil {
		return e
	}
	if *home == "" {
		return tss.ErrConfig
	}
	var root [32]byte
	var cert maintenance.Certificate
	if args[0] == "epoch-recover" {
		raw, e := store.ReadPublic(*certificate, maintenance.MaxCertificateBytes)
		if e != nil {
			return e
		}
		if e = maintenance.Decode(raw, &cert, maintenance.MaxCertificateBytes); e != nil {
			return e
		}
		if _, e = cert.Canonical(); e != nil {
			return e
		}
		root = cert.Next.RootID
		if *rootText != "" {
			r, e := decode32(*rootText)
			if e != nil || r != root {
				return tss.ErrAuth
			}
		}
	} else {
		var e error
		root, e = decode32(*rootText)
		if e != nil {
			return e
		}
		if *certificate != "" {
			return tss.ErrConfig
		}
	}
	s, e := keystore.Open(*home)
	if e != nil {
		return e
	}
	defer s.Close()
	if e = s.Recover(); e != nil {
		return e
	}
	if e = s.RecoverEpochs(); e != nil {
		return e
	}
	if e = s.RecoverOperations(); e != nil {
		return e
	}
	if args[0] == "epoch-recover" {
		if e = s.ActivateEpoch(cert); e != nil {
			return e
		}
	}
	status, e := s.CurrentStatus(root)
	if e != nil {
		return e
	}
	if e = s.Close(); e != nil {
		return e
	}
	return json.NewEncoder(out).Encode(status)
}
func runMaintenanceCommand(ctx context.Context, args []string, out io.Writer) error {
	f := flags(args[0])
	parent := f.String("state-parent", "", "")
	report := f.String("report", "", "")
	scenario := f.String("scenario", "replace", "")
	if args[0] == "refresh" {
		*scenario = "refresh3"
	}
	if e := parse(f, args[1:]); e != nil {
		return e
	}
	if *parent == "" {
		return tss.ErrConfig
	}
	if args[0] == "refresh" && *scenario != "refresh3" && *scenario != "refresh4" {
		return tss.ErrConfig
	}
	binary, e := os.Executable()
	if e != nil {
		return tss.ErrIO
	}
	lifetime, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	r, e := runner.RunMaintenanceValidation(lifetime, binary, *parent, *scenario)
	if e != nil {
		return e
	}
	if e = savePublic(*report, r); e != nil {
		return e
	}
	return json.NewEncoder(out).Encode(r)
}
