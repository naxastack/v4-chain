package btcprimitivesvalidation

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/rpcclient"
)

// A local protocol fixture checks the existing client API, not a live Core node.
func TestReadOnlyRPCClientAPIs(t *testing.T) {
	genesis := chaincfg.MainNetParams.GenesisBlock
	var blockBytes, txBytes bytes.Buffer
	if err := genesis.Serialize(&blockBytes); err != nil {
		t.Fatal(err)
	}
	if err := genesis.Transactions[0].Serialize(&txBytes); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, "invalid fixture request", http.StatusBadRequest)
			return
		}
		var result string
		switch request.Method {
		case "getblockhash":
			result = genesis.BlockHash().String()
		case "getblock":
			result = hex.EncodeToString(blockBytes.Bytes())
		case "getrawtransaction":
			result = hex.EncodeToString(txBytes.Bytes())
		default:
			http.Error(w, "unexpected fixture method", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(struct {
			Result string          `json:"result"`
			Error  any             `json:"error"`
			ID     json.RawMessage `json:"id"`
		}{Result: result, ID: request.ID})
	}))
	defer server.Close()
	client, err := rpcclient.New(&rpcclient.ConnConfig{
		Host: strings.TrimPrefix(server.URL, "http://"),
		User: "fixture", Pass: "fixture", HTTPPostMode: true, DisableTLS: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Shutdown()
	hash, err := client.GetBlockHash(0)
	if err != nil || *hash != genesis.BlockHash() {
		t.Fatalf("GetBlockHash: %v, %v", hash, err)
	}
	block, err := client.GetBlock(hash)
	if err != nil || block.BlockHash() != genesis.BlockHash() {
		t.Fatalf("GetBlock: %v", err)
	}
	txid := genesis.Transactions[0].TxHash()
	tx, err := client.GetRawTransaction(&txid)
	if err != nil || *tx.Hash() != txid || tx.MsgTx().TxOut[0].Value != 5_000_000_000 {
		t.Fatalf("GetRawTransaction: %v", err)
	}
}
