package registry

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/transport"
	"net/http"
	"net/url"
	"strconv"
)

// Gateway is restricted to the operator's synchronized local naxa API. It does
// not make untrusted remote RPC state authentic by checking a public digest.
type Gateway struct {
	endpoint string
	http     *transport.Client
}

func (g *Gateway) Close() {
	if g != nil {
		g.http.Close()
	}
}

func NewGateway(endpoint string) (*Gateway, error) {
	if e := transport.Endpoint(endpoint); e != nil {
		return nil, e
	}
	return &Gateway{endpoint: endpoint, http: transport.New()}, nil
}
func (g *Gateway) get(ctx context.Context, path string, height uint64, out any) error {
	req, e := http.NewRequestWithContext(ctx, "GET", g.endpoint+path, nil)
	if e != nil {
		return e
	}
	if height > 0 {
		req.Header.Set("x-cosmos-block-height", strconv.FormatUint(height, 10))
	}
	body, e := g.http.Do(req)
	if e != nil {
		return e
	}
	return json.Unmarshal(body, out)
}
func (g *Gateway) Page(ctx context.Context, ref *Ref, key []byte) (Page, error) {
	var sync struct {
		Syncing *bool `json:"syncing"`
	}
	if e := g.get(ctx, "/cosmos/base/tendermint/v1beta1/syncing", 0, &sync); e != nil {
		return Page{}, e
	}
	if sync.Syncing == nil || *sync.Syncing {
		return Page{}, ErrSnapshot
	}
	query := url.Values{"pagination.limit": {"50"}}
	var height uint64
	if ref != nil {
		height = ref.Height
		v := map[string]string{"naxa_chain_id": ref.ChainID, "network": ref.Network, "bitcoin_genesis": base64.StdEncoding.EncodeToString(ref.Genesis), "naxa_height": fmt.Sprint(ref.Height), "naxa_block_id": base64.StdEncoding.EncodeToString(ref.BlockID), "registry_version": fmt.Sprint(ref.Version), "snapshot_digest": base64.StdEncoding.EncodeToString(ref.Digest), "control_script_digest": base64.StdEncoding.EncodeToString(ref.ControlDigest)}
		for k, value := range v {
			query.Set("snapshot."+k, value)
		}
	}
	if len(key) > 0 {
		query.Set("pagination.key", base64.StdEncoding.EncodeToString(key))
	}
	var response struct {
		Snapshot   Ref       `json:"snapshot"`
		Addresses  []Address `json:"addresses"`
		Controls   [][]byte  `json:"control_scripts"`
		Anchor     Point     `json:"scan_anchor"`
		Tip        Point     `json:"accepted_tip"`
		Pagination struct {
			Next  []byte `json:"next_key"`
			Total uint64 `json:"total,string"`
		} `json:"pagination"`
	}
	if e := g.get(ctx, "/naxa/btcbridge/v1/registry-snapshot?"+query.Encode(), height, &response); e != nil {
		return Page{}, e
	}
	return Page{Snapshot: response.Snapshot, Addresses: response.Addresses, Controls: response.Controls, Anchor: response.Anchor, Tip: response.Tip, Next: response.Pagination.Next, Total: response.Pagination.Total}, nil
}
