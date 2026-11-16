package registry

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/cosmos/gogoproto/jsonpb"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGatewayV2PinsCompleteTypedReference(t *testing.T) {
	ref := emptyWireRef(t)
	encoded, e := (&jsonpb.Marshaler{OrigName: true}).MarshalToString(&ref)
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cosmos/base/tendermint/v1beta1/syncing" {
			w.Write([]byte(`{"syncing":false}`))
			return
		}
		calls++
		if r.URL.Path == "/naxa/btcbridge/v2/registry-manifest" {
			w.Write([]byte(`{"snapshot":` + encoded + `}`))
			return
		}
		q := r.URL.Query()
		if r.Header.Get("x-cosmos-block-height") != "1" || q.Get("snapshot.state.wallet_id") == "" || q.Get("snapshot.state.generation_rule") != "1" || q.Get("snapshot.snapshot_digest") == "" || q.Get("limit") != "128" {
			t.Error("incomplete fixed query", r.URL)
		}
		w.Write([]byte(`{"snapshot":` + encoded + `,"events":[],"next_revision":"0","complete":true}`))
	}))
	defer srv.Close()
	g, e := NewGateway(srv.URL)
	if e != nil {
		t.Fatal(e)
	}
	defer g.Close()
	got, e := g.ManifestV2(context.Background())
	if e != nil || !bytes.Equal(got.SnapshotDigest, ref.SnapshotDigest) {
		t.Fatal(e)
	}
	events, next, done, e := g.RevisionsV2(context.Background(), got, 0, 128)
	if e != nil || len(events) != 0 || next != 0 || !done || calls != 2 {
		t.Fatal(events, next, done, calls, e)
	}
}
func TestGatewayV2RejectsChangedRefAndNonAdvancingPage(t *testing.T) {
	ref := emptyWireRef(t)
	for _, kind := range []string{"changed", "empty"} {
		t.Run(kind, func(t *testing.T) {
			returned := ref
			if kind == "changed" {
				returned.NaxaHeight++
				returned.SnapshotDigest, _ = rw.SnapshotDigest(returned)
			}
			encoded, _ := (&jsonpb.Marshaler{OrigName: true}).MarshalToString(&returned)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/cosmos/base/tendermint/v1beta1/syncing" {
					w.Write([]byte(`{"syncing":false}`))
					return
				}
				json.NewEncoder(w).Encode(map[string]any{"snapshot": json.RawMessage(encoded), "events": []any{}, "next_revision": "0", "complete": false})
			}))
			defer srv.Close()
			g, _ := NewGateway(srv.URL)
			defer g.Close()
			if _, _, _, e := g.RevisionsV2(context.Background(), ref, 0, 128); e == nil {
				t.Fatal("unsafe response accepted")
			}
		})
	}
}
