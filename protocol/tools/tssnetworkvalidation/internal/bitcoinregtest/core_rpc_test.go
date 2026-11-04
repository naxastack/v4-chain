package bitcoinregtest

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExactSatoshi(t *testing.T) {
	for text, want := range map[string]int64{"0": 0, "0.00000001": 1, "0.00100000": 100000, "1.5": 150000000, "21000000.00000000": maxMoney} {
		got, e := parseSatoshi(json.RawMessage(text))
		if e != nil || got != want {
			t.Fatal("exact amount", text, got, e)
		}
	}
	for _, text := range []string{"-1", "1e-8", "0.000000001", "21000000.00000001", "999999999999999999999", "null", "\"0.1\"", ".1", "01", "1."} {
		if _, e := parseSatoshi(json.RawMessage(text)); e == nil {
			t.Fatal("invalid amount", text)
		}
	}
}

func TestTraceOmitsCredentialArguments(t *testing.T) {
	for _, method := range []string{"walletpassphrase", "importprivkey", "unknown", "createwallet"} {
		args := []string{"sensitive-secret", "another-private-argument"}
		if len(publicArguments(method, args)) != 0 {
			t.Fatal("private RPC arguments would be logged")
		}
	}
	if got := publicArguments("sendrawtransaction", []string{"public-witness-transaction"}); len(got) != 1 {
		t.Fatal("public transaction evidence omitted")
	}
}
func fakeCLI(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "bitcoin-cli")
	if e := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0700); e != nil {
		t.Fatal(e)
	}
	return p
}
func TestRPCBoundaries(t *testing.T) {
	cnull := CLIClient{Binary: fakeCLI(t, "exit 0"), StateDir: t.TempDir(), Port: 19463}
	var null json.RawMessage
	if e := cnull.Call(context.Background(), "gettxout", nil, &null); e != nil || string(null) != "null" {
		t.Fatal("bitcoin-cli null output", e)
	}
	ctext := CLIClient{Binary: fakeCLI(t, "printf 'bcrt1-test-address\\n'"), StateDir: t.TempDir(), Port: 19463}
	var text string
	if e := ctext.Call(context.Background(), "getnewaddress", nil, &text); e != nil || text != "bcrt1-test-address" {
		t.Fatal("bitcoin-cli string output", e)
	}
	for _, tc := range []struct {
		name, body string
		kind       error
	}{
		{"json", "printf '{\"chain\":\"regtest\"}'", nil},
		{"invalid-json", "printf broken", ErrCoreRPC},
		{"exit", "printf 'sensitive-error' >&2; exit 3", ErrCoreRPC},
		{"limit", "yes x | head -c 1100000", ErrResourceBudget},
		{"stderr-limit", "yes x | head -c 1100000 >&2", ErrResourceBudget},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := CLIClient{Binary: fakeCLI(t, tc.body), StateDir: t.TempDir(), Port: 19463}
			var result map[string]any
			e := c.Call(context.Background(), "getblockchaininfo", nil, &result)
			if tc.kind == nil {
				if e != nil || result["chain"] != "regtest" {
					t.Fatal("RPC decode")
				}
			} else if !errors.Is(e, tc.kind) {
				t.Fatal("RPC error class", e)
			}
			if e != nil && e.Error() == "sensitive-error" {
				t.Fatal("stderr leak")
			}
		})
	}
	c := CLIClient{Binary: fakeCLI(t, "exec sleep 10"), StateDir: t.TempDir(), Port: 19463}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	if e := c.Call(ctx, "getblockchaininfo", nil, new(any)); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal("deadline", e)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("cancel did not reap CLI")
	}
	ctx, cancel2 := context.WithCancel(context.Background())
	cancel2()
	if e := c.Call(ctx, "stop", nil, new(any)); !errors.Is(e, context.Canceled) {
		t.Fatal("pre-cancel")
	}
}

func TestCaptureAndLiteralArguments(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := &limitedCapture{limit: 4, cancel: cancel}
	if n, e := w.Write([]byte("1234")); e != nil || n != 4 {
		t.Fatal("exact limit")
	}
	if _, e := w.Write([]byte("5")); !errors.Is(e, ErrResourceBudget) || ctx.Err() == nil || w.data.Len() != 4 {
		t.Fatal("overflow not bounded")
	}
	c := CLIClient{Binary: fakeCLI(t, `for arg; do last="$arg"; done; printf '%s' "$last"`), StateDir: t.TempDir(), Port: 19463}
	literal := "literal; $(not-a-command) `not-a-command`"
	var got string
	if e := c.Call(context.Background(), "echo", []string{literal}, &got); e != nil || got != literal {
		t.Fatal("arguments not literal")
	}
}
