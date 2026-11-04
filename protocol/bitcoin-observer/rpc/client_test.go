package rpc

import (
	"context"
	"encoding/json"
	"github.com/btcsuite/btcd/chaincfg"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBTCJSONCodecAndReadOnlyMethods(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "test" || p != "test" {
			t.Error("missing RPC auth")
		}
		var req struct {
			ID     json.RawMessage   `json:"id"`
			Method string            `json:"method"`
			Params []json.RawMessage `json:"params"`
		}
		if e := json.NewDecoder(r.Body).Decode(&req); e != nil {
			t.Error(e)
		}
		if req.Method != "getblockhash" || string(req.Params[0]) != "0" {
			t.Error(req.Method)
		}
		calls++
		_ = json.NewEncoder(w).Encode(map[string]any{"id": req.ID, "result": chaincfg.RegressionNetParams.GenesisHash.String(), "error": nil})
	}))
	defer server.Close()
	client, e := New(server.URL, "test", "test")
	if e != nil {
		t.Fatal(e)
	}
	h, e := client.Hash(context.Background(), 0)
	if e != nil || h != *chaincfg.RegressionNetParams.GenesisHash || calls != 1 {
		t.Fatal(h, e, calls)
	}
}
func TestWrongResponseIDAndRPCError(t *testing.T) {
	for _, body := range []string{`{"result":"00","error":null,"id":99}`, `{"result":null,"error":{"code":-5,"message":"private data"},"id":1}`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
		client, _ := New(server.URL, "test", "test")
		if _, e := client.Hash(context.Background(), 0); e == nil {
			t.Fatal("accepted response")
		}
		server.Close()
	}
}
