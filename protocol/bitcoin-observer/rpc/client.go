// Package rpc adapts THORNode's read-only RPC separation to btcd btcjson codecs.
// It deliberately exposes no wallet, signing or broadcast method.
package rpc

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/btcsuite/btcd/btcjson"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/transport"
	"net/http"
	"sync/atomic"
)

type Client struct {
	endpoint, user, password string
	http                     *transport.Client
	sequence                 atomic.Uint64
}

func New(endpoint, user, password string) (*Client, error) {
	if e := transport.Endpoint(endpoint); e != nil {
		return nil, e
	}
	if user == "" || password == "" {
		return nil, errors.New("RPC credentials required")
	}
	return &Client{endpoint: endpoint, user: user, password: password, http: transport.New()}, nil
}
func (c *Client) call(ctx context.Context, cmd any, out any) error {
	id := c.sequence.Add(1)
	data, e := btcjson.MarshalCmd(btcjson.RpcVersion1, id, cmd)
	if e != nil {
		return e
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(data))
	if e != nil {
		return e
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(c.user, c.password)
	body, e := c.http.Do(req)
	if e != nil {
		return e
	}
	var response btcjson.Response
	if e = json.Unmarshal(body, &response); e != nil {
		return e
	}
	if response.Error != nil {
		return errors.New("Bitcoin RPC rejected read request")
	}
	if response.ID == nil || *response.ID != float64(id) {
		return errors.New("RPC response identity mismatch")
	}
	return json.Unmarshal(response.Result, out)
}
func (c *Client) Hash(ctx context.Context, height int64) (chainhash.Hash, error) {
	var s string
	e := c.call(ctx, btcjson.NewGetBlockHashCmd(height), &s)
	if e != nil {
		return chainhash.Hash{}, e
	}
	h, e := chainhash.NewHashFromStr(s)
	if e != nil {
		return chainhash.Hash{}, e
	}
	return *h, nil
}
func (c *Client) Block(ctx context.Context, hash chainhash.Hash) ([]byte, error) {
	var s string
	e := c.call(ctx, btcjson.NewGetBlockCmd(hash.String(), btcjson.Int(0)), &s)
	if e != nil {
		return nil, e
	}
	return hex.DecodeString(s)
}
func (c *Client) Locate(ctx context.Context, txid chainhash.Hash) (scan.Located, error) {
	var tx btcjson.TxRawResult
	if e := c.call(ctx, btcjson.NewGetRawTransactionCmd(txid.String(), btcjson.Int(1)), &tx); e != nil {
		return scan.Located{}, e
	}
	if tx.Txid != txid.String() || tx.BlockHash == "" {
		return scan.Located{}, errors.New("transaction has no confirmed block")
	}
	h, e := chainhash.NewHashFromStr(tx.BlockHash)
	if e != nil {
		return scan.Located{}, e
	}
	var header btcjson.GetBlockHeaderVerboseResult
	if e = c.call(ctx, btcjson.NewGetBlockHeaderCmd(h.String(), btcjson.Bool(true)), &header); e != nil {
		return scan.Located{}, e
	}
	if header.Hash != h.String() || header.Height < 0 {
		return scan.Located{}, errors.New("invalid located block")
	}
	return scan.Located{BlockHash: *h, Height: int64(header.Height)}, nil
}
