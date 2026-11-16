package types_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/cosmos/gogoproto/proto"
	observerregistry "github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
	types "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/grpc-ecosystem/grpc-gateway/runtime"
)

type fixedRegistryServer struct {
	types.UnimplementedQueryServer
	ref   rw.RegistrySnapshotRefV2
	t     *testing.T
	calls int
}

func (s *fixedRegistryServer) RegistryManifestV2(context.Context, *types.QueryRegistryManifestV2Request) (*types.QueryRegistryManifestV2Response, error) {
	return &types.QueryRegistryManifestV2Response{Snapshot: s.ref}, nil
}
func (s *fixedRegistryServer) RegistryRevisionsV2(ctx context.Context, req *types.QueryRegistryRevisionsV2Request) (*types.QueryRegistryRevisionsV2Response, error) {
	s.calls++
	if req.Snapshot == nil || !proto.Equal(req.Snapshot, &s.ref) || req.AfterRevision != 0 || req.Limit != 128 {
		s.t.Errorf("typed query lost fields: %+v", req)
	}
	return &types.QueryRegistryRevisionsV2Response{Snapshot: s.ref, Complete: true}, nil
}
func TestObserverV2ClientAgainstGeneratedGateway(t *testing.T) {
	g := chaincfg.RegressionNetParams.GenesisHash
	wallet := bytes.Repeat([]byte{7}, 32)
	m := core.RegistryManifestV2{Format: 2, ChainID: "naxa", Network: "regtest", Genesis: g[:], PolicyVersion: 1, RootBindingDigest: bytes.Repeat([]byte{1}, 32)}
	m, e := core.InitialPublicManifest(m, wallet, 1)
	if e != nil {
		t.Fatal(e)
	}
	ref := rw.RegistrySnapshotRefV2{State: rw.StateFromCore(m, wallet, 1), NaxaHeight: 5, NaxaBlockId: bytes.Repeat([]byte{4}, 32), ScanAnchor: rw.RegistryHeaderV2{Hash: g[:]}, AcceptedTip: rw.RegistryHeaderV2{Hash: g[:]}, DigestAlgorithm: rw.DigestAlgorithmV2}
	ref.SnapshotDigest, _ = rw.SnapshotDigest(ref)
	server := &fixedRegistryServer{ref: ref, t: t}
	mux := runtime.NewServeMux()
	if e = types.RegisterQueryHandlerServer(context.Background(), mux, server); e != nil {
		t.Fatal(e)
	}
	httpmux := http.NewServeMux()
	httpmux.HandleFunc("/cosmos/base/tendermint/v1beta1/syncing", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"syncing":false}`)) })
	httpmux.Handle("/", mux)
	httpserver := httptest.NewServer(httpmux)
	defer httpserver.Close()
	client, e := observerregistry.NewGateway(httpserver.URL)
	if e != nil {
		t.Fatal(e)
	}
	defer client.Close()
	got, e := client.ManifestV2(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	events, next, done, e := client.RevisionsV2(context.Background(), got, 0, 128)
	if e != nil || len(events) != 0 || next != 0 || !done || server.calls != 1 {
		t.Fatal(events, next, done, server.calls, e)
	}
}
