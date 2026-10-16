package btcprimitivesvalidation

import (
	"os"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/rpcclient"
)

func TestLiveCoreReadAPIs(t *testing.T) {
	if os.Getenv("D10_LIVE_CORE") != "1" {
		t.Skip("explicit isolated Core opt-in required")
	}
	// This test is deliberately pinned to the isolated regtest RPC. No endpoint
	// or credential can be silently redirected to a public network.
	cookie, err := os.ReadFile("/home/peter/naxa-btc-scan-regtest-1/bitcoin/regtest/.cookie")
	if err != nil {
		t.Fatal("isolated RPC cookie unavailable")
	}
	credentials := strings.SplitN(strings.TrimSpace(string(cookie)), ":", 2)
	if len(credentials) != 2 {
		t.Fatal("invalid cookie structure")
	}
	client, err := rpcclient.New(&rpcclient.ConnConfig{Host: "127.0.0.1:18443", User: credentials[0], Pass: credentials[1], HTTPPostMode: true, DisableTLS: true}, nil)
	if err != nil {
		t.Fatal("cannot initialize isolated client")
	}
	defer client.Shutdown()
	genesis, err := client.GetBlockHash(0)
	if err != nil {
		t.Fatal(err)
	}
	if *genesis != *chaincfg.RegressionNetParams.GenesisHash {
		t.Fatal("wrong Bitcoin network")
	}
	height, err := client.GetBlockCount()
	if err != nil || height < 105 {
		t.Fatalf("fixture height: %d, %v", height, err)
	}
	hash, err := client.GetBlockHash(height)
	if err != nil {
		t.Fatal(err)
	}
	block, err := client.GetBlock(hash)
	if err != nil || block.BlockHash() != *hash || len(block.Transactions) == 0 {
		t.Fatal("full block RPC mismatch")
	}
	txid := block.Transactions[0].TxHash()
	tx, err := client.GetRawTransaction(&txid)
	if err != nil || *tx.Hash() != txid {
		t.Fatal("txindex/raw transaction RPC mismatch")
	}
	for _, output := range tx.MsgTx().TxOut {
		if output.Value < 0 || output.Value > 21000000*100000000 {
			t.Fatal("integer output out of range")
		}
	}
	t.Logf("real Core regtest: height=%d hash=%s; block and raw transaction APIs passed", height, hash)
}
