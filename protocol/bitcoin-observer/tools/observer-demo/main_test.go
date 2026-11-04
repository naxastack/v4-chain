package main

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"flag"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultP2PDoesNotFallbackToRPC(t *testing.T) {
	args, flags := os.Args, flag.CommandLine
	defer func() { os.Args = args; flag.CommandLine = flags }()
	flag.CommandLine = flag.NewFlagSet("observer-test", flag.ContinueOnError)
	os.Args = []string{"observer-test", "--cookie", "not-read", "--naxa-api", "http://127.0.0.1:1", "--chain-id", "naxa-test", "--height", "0"}
	if err := run(); err == nil || !strings.Contains(err.Error(), "no RPC fallback") {
		t.Fatal("default path silently used RPC", err)
	}
}

func TestDemoGenesisReadOnlyPipeline(t *testing.T) {
	g := chaincfg.RegressionNetParams.GenesisHash
	var raw bytes.Buffer
	_ = chaincfg.RegressionNetParams.GenesisBlock.Serialize(&raw)
	bitcoin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Error(e)
		}
		var result string
		switch req.Method {
		case "getblockhash":
			result = g.String()
		case "getblock":
			result = hex.EncodeToString(raw.Bytes())
		default:
			t.Error("unexpected RPC method", req.Method)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": req.ID, "result": result, "error": nil})
	}))
	defer bitcoin.Close()
	scripts := [][]byte{append([]byte{0, 20}, bytes.Repeat([]byte{1}, 20)...)}
	ref := registry.Ref{ChainID: "naxa-test", Network: "regtest", Genesis: g[:], Height: 1, BlockID: bytes.Repeat([]byte{1}, 32), Digest: bytes.Repeat([]byte{2}, 32), ControlDigest: registry.Digest(g[:], scripts)}
	naxa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cosmos/base/tendermint/v1beta1/syncing" {
			_, _ = w.Write([]byte(`{"syncing":false}`))
			return
		}
		if r.Method != "GET" || r.URL.Path != "/naxa/btcbridge/v1/registry-snapshot" {
			t.Error("unexpected chain call", r.Method, r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"snapshot": ref, "control_scripts": scripts, "scan_anchor": registry.Point{Hash: g[:]}, "accepted_tip": registry.Point{Hash: g[:]}, "pagination": map[string]any{"total": "0"}})
	}))
	defer naxa.Close()
	cookie := filepath.Join(t.TempDir(), "cookie")
	if e := os.WriteFile(cookie, []byte("test:test"), 0600); e != nil {
		t.Fatal(e)
	}
	savedArgs, savedFlags, savedOut := os.Args, flag.CommandLine, os.Stdout
	defer func() { os.Args = savedArgs; flag.CommandLine = savedFlags; os.Stdout = savedOut }()
	flag.CommandLine = flag.NewFlagSet("observer-test", flag.ContinueOnError)
	os.Args = []string{"observer-test", "--bitcoin-source", "rpc", "--bitcoin-rpc", bitcoin.URL, "--cookie", cookie, "--naxa-api", naxa.URL, "--chain-id", "naxa-test", "--height", "0"}
	out, e := os.CreateTemp(t.TempDir(), "output")
	if e != nil {
		t.Fatal(e)
	}
	defer out.Close()
	os.Stdout = out
	if e = run(); e != nil {
		t.Fatal(e)
	}
	_, _ = out.Seek(0, io.SeekStart)
	var result struct {
		Genesis bool
		Events  []any
	}
	if e = json.NewDecoder(out).Decode(&result); e != nil || !result.Genesis || len(result.Events) != 0 {
		t.Fatal(result, e)
	}
	t.Log("demo completed gateway -> fixed index -> btcjson RPC -> full genesis decode -> JSON; no write transaction")
}
