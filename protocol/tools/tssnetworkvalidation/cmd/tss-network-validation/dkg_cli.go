package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	worker "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"io"
	"naxa.local/tssnetworkvalidation/internal/runner"
	"os"
	"path/filepath"
	"time"
)

func decode32(s string) ([32]byte, error) {
	var out [32]byte
	raw, e := hex.DecodeString(s)
	if e != nil || len(raw) != 32 {
		return out, tss.ErrConfig
	}
	copy(out[:], raw)
	return out, nil
}
func savePublic(path string, v any) error {
	if path == "" {
		return nil
	}
	raw, e := json.Marshal(v)
	if e != nil {
		return tss.ErrProtocol
	}
	return store.WritePublicExclusive(path, raw)
}
func runDKGWorker(ctx context.Context, home, node, ready, authFile string, m manifest.Manifest, out io.Writer) error {
	raw, e := store.ReadPublic(authFile, 8192)
	if e != nil {
		return e
	}
	var auth []dkg.AuthDescriptor
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if e = dec.Decode(&auth); e != nil {
		return tss.ErrProtocol
	}
	canonical, e := json.Marshal(auth)
	if e != nil || !bytes.Equal(canonical, raw) {
		return tss.ErrProtocol
	}
	w, e := worker.NewDKGWorker(home, node, m, auth)
	if e != nil {
		return e
	}
	lifetime, cancel := context.WithTimeout(ctx, time.Duration(m.Limits.ProbeMS)*time.Millisecond)
	defer cancel()
	summary, e := w.Run(lifetime, func(s worker.DKGSummary) error { return savePublic(ready, s) })
	if e != nil {
		return e
	}
	return json.NewEncoder(out).Encode(summary)
}
func runDKGCommand(ctx context.Context, args []string, out io.Writer) (retErr error) {
	f := flags(args[0])
	switch args[0] {
	case "init-dkg":
		home := f.String("home", "", "")
		node := f.String("node-id", "", "")
		network := f.String("network-id", "", "")
		public := f.String("public-out", "", "")
		if e := parse(f, args[1:]); e != nil {
			return e
		}
		n, e := decode32(*network)
		if e != nil {
			return e
		}
		id, e := store.LoadIdentity(*home)
		if e != nil {
			return e
		}
		s, e := keystore.Open(*home)
		if e != nil {
			return e
		}
		d, e := s.InitAuth(n, *node, id)
		ce := s.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
		if e = savePublic(*public, d); e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(d)
	case "dkg":
		parent := f.String("state-parent", "", "")
		report := f.String("report", "", "")
		n := f.Int("members", 3, "")
		threshold := f.Int("threshold", 2, "")
		if e := parse(f, args[1:]); e != nil {
			return e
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
		lifetime, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		r, e := runner.RunDKG(lifetime, binary, *parent, *n, *threshold)
		if e != nil {
			return e
		}
		if e = savePublic(*report, r); e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(r)
	case "root-status", "root-recover":
		home := f.String("home", "", "")
		rootID := f.String("root-id", "", "")
		certificate := f.String("activation-certificate", "", "")
		public := f.String("public-out", "", "")
		if e := parse(f, args[1:]); e != nil {
			return e
		}
		s, e := keystore.Open(*home)
		if e != nil {
			return e
		}
		defer func() { retErr = errors.Join(retErr, s.Close()) }()
		if e = s.Recover(); e != nil {
			return e
		}
		var root [32]byte
		if args[0] == "root-recover" {
			raw, e := store.ReadPublic(*certificate, dkg.MaxCertificateBytes)
			if e != nil {
				return e
			}
			c, e := dkg.DecodeActivation(raw)
			if e != nil {
				return e
			}
			if e = s.Activate(c); e != nil {
				return e
			}
			root = c.Root.RootID
		} else {
			root, e = decode32(*rootID)
			if e != nil {
				return e
			}
		}
		status, e := s.Status(root)
		if e != nil {
			return e
		}
		id, e := store.LoadIdentity(*home)
		if e != nil {
			return e
		}
		localFound := false
		for _, v := range status.Root.Members {
			if v.PeerID == id.PeerID() {
				expected := dkg.AuthDescriptor{Version: 1, NetworkID: status.Root.NetworkID, NodeID: v.NodeID, PeerID: v.PeerID, IdentityPublic: v.IdentityPublic, AuthPublic: v.AuthPublic, Signature: v.AuthSignature}
				if e = s.CheckAuth(expected, id); e != nil {
					return e
				}
				localFound = true
			}
		}
		if !localFound {
			return tss.ErrAuth
		}
		// No status/report is emitted until the local capability has closed.
		if e = s.Close(); e != nil {
			return e
		}
		if e = savePublic(*public, status); e != nil {
			return e
		}
		return json.NewEncoder(out).Encode(status)
	}
	return tss.ErrConfig
}
