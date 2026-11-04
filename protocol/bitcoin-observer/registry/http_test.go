package registry

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGatewayFixedRefAndSyncGate(t *testing.T) {
	p := testPage()
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cosmos/base/tendermint/v1beta1/syncing" {
			_, _ = w.Write([]byte(`{"syncing":false}`))
			return
		}
		calls++
		if r.Header.Get("x-cosmos-block-height") != "1" || r.URL.Query().Get("snapshot.naxa_height") != "1" || r.URL.Query().Get("snapshot.naxa_chain_id") != "naxa-test" || r.URL.Query().Get("pagination.key") != base64.StdEncoding.EncodeToString([]byte{1}) {
			t.Error("not pinned to fixed historical query", r.URL)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"snapshot": p.Snapshot, "addresses": p.Addresses, "control_scripts": p.Controls, "scan_anchor": p.Anchor, "accepted_tip": p.Tip, "pagination": map[string]any{"total": "1", "next_key": ""}})
	}))
	defer server.Close()
	gateway, _ := NewGateway(server.URL)
	got, e := gateway.Page(context.Background(), &p.Snapshot, []byte{1})
	if e != nil || calls != 1 || !bytes.Equal(got.Snapshot.Genesis, p.Snapshot.Genesis) {
		t.Fatal(got, e)
	}
	for _, body := range []string{`{"syncing":true}`, `{}`, `invalid`} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
		g, _ := NewGateway(srv.URL)
		if _, e := g.Page(context.Background(), nil, nil); e == nil {
			t.Fatal("unsafe sync status accepted")
		}
		srv.Close()
	}
}
