package scan_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/rpc"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestLiveCoreCompleteDiscovery(t *testing.T) {
	if os.Getenv("D12_LIVE_CORE") != "1" {
		t.Skip("explicit isolated regtest opt-in required")
	}
	root := "/home/peter/naxa-btc-scan-regtest-1"
	cookie, e := os.ReadFile(root + "/bitcoin/regtest/.cookie")
	if e != nil {
		t.Fatal("cookie unavailable")
	}
	auth := strings.SplitN(strings.TrimSpace(string(cookie)), ":", 2)
	if len(auth) != 2 {
		t.Fatal("invalid cookie")
	}
	client, e := rpc.New("http://127.0.0.1:18443", auth[0], auth[1])
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cli := func(args ...string) []byte {
		t.Helper()
		all := append([]string{"-regtest", "-datadir=" + root + "/bitcoin", "-rpcport=18443", "-rpcwallet=d10-fixture"}, args...)
		b, e := exec.CommandContext(ctx, root+"/bitcoin-28.1/bin/bitcoin-cli", all...).Output()
		if e != nil {
			t.Fatal("isolated test CLI failed", args[0])
		}
		return bytes.TrimSpace(b)
	}
	var controls [][]byte
	var addresses []registry.Address
	public := map[string]string{}
	g := chaincfg.RegressionNetParams.GenesisHash
	for n, name := range []string{"alice", "bob", "internal"} {
		var p struct {
			Address string `json:"address"`
			Script  string `json:"scriptPubKey"`
		}
		raw, e := os.ReadFile(root + "/public/" + name + "-bitcoin.json")
		if e != nil || json.Unmarshal(raw, &p) != nil {
			t.Fatal("missing public input")
		}
		s, e := hex.DecodeString(p.Script)
		if e != nil {
			t.Fatal(e)
		}
		controls = append(controls, s)
		public[name] = p.Address
		if n < 2 {
			addresses = append(addresses, registry.Address{ID: uint64(n + 1), Recipient: name, Script: s, Status: "Registered", ScanStartBlock: registry.Point{Hash: g[:]}})
		}
	}
	// These bindings are a local consumer fixture, not an on-chain registration.
	page := registry.Page{Snapshot: registry.Ref{ChainID: "naxa-btc-scan-regtest-1", Network: "regtest", Genesis: g[:], Height: 1, BlockID: bytes.Repeat([]byte{1}, 32), Version: 2, Digest: bytes.Repeat([]byte{2}, 32), ControlDigest: registry.Digest(g[:], controls)}, Controls: controls, Addresses: addresses, Total: 2, Anchor: registry.Point{Hash: g[:]}}
	index, e := registry.NewIndex("naxa-btc-scan-regtest-1", page)
	if e != nil {
		t.Fatal(e)
	}
	if got := hex.EncodeToString(page.Snapshot.ControlDigest); got != "bff6daa1ac8f4ccf87fe5562ec9f9a9e16c5685183be7886fc7b0feb4030d8a7" {
		t.Fatal("D10/D11 golden mismatch", got)
	}
	var wallets []string
	if e = json.Unmarshal(cli("listwallets"), &wallets); e != nil {
		t.Fatal(e)
	}
	loaded := false
	for _, name := range wallets {
		loaded = loaded || name == "d10-fixture"
	}
	if !loaded {
		_ = cli("loadwallet", "d10-fixture")
	}
	payments := `{"` + public["alice"] + `":0.00001000,"` + public["bob"] + `":0.00002000}`
	txtext := string(cli("sendmany", "", payments))
	txid, e := chainhash.NewHashFromStr(txtext)
	if e != nil {
		t.Fatal(e)
	}
	var hashes []string
	if e = json.Unmarshal(cli("generatetoaddress", "1", public["internal"]), &hashes); e != nil {
		t.Fatal(e)
	}
	h, e := chainhash.NewHashFromStr(hashes[0])
	if e != nil {
		t.Fatal(e)
	}
	loc, e := client.Locate(ctx, *txid)
	if e != nil {
		t.Fatal(e)
	}
	parent, e := client.Hash(ctx, loc.Height-1)
	if e != nil {
		t.Fatal(e)
	}
	result, e := scan.Read(ctx, client, index, scan.DefaultConfig(), loc.Height, &parent)
	if e != nil {
		t.Fatal(e)
	}
	if result.Hash != *h {
		t.Fatal("wrong read block")
	}
	found := map[string]int64{}
	for _, v := range result.Events {
		if v.Kind == scan.Output && v.TxID == *txid {
			found[v.Recipient] += v.AmountSat
		}
	}
	if found["alice"] != 1000 || found["bob"] != 2000 {
		t.Fatal(found)
	}
	for _, proof := range result.Evidence {
		current := proof.TxID
		index := proof.TxIndex
		for _, sib := range proof.Siblings {
			if index&1 == 0 {
				current = chainhash.DoubleHashH(append(append([]byte{}, current[:]...), sib[:]...))
			} else {
				current = chainhash.DoubleHashH(append(append([]byte{}, sib[:]...), current[:]...))
			}
			index >>= 1
		}
		var header wire.BlockHeader
		if e := header.Deserialize(bytes.NewReader(proof.Header)); e != nil {
			t.Fatal(e)
		}
		if index != 0 || current != header.MerkleRoot || header.BlockHash() != proof.BlockHash {
			t.Fatal("invalid proof shape, root or block identity")
		}
	}
	t.Logf("real Core 28.1 regtest height=%d hash=%s payment=%s events=%d evidence=%d; alice=1000 sat bob=2000 sat; local registry fixture only", result.Height, result.Hash, txid, len(result.Events), len(result.Evidence))
	genesis, e := scan.Read(ctx, client, index, scan.DefaultConfig(), 0, nil)
	if e != nil || len(genesis.Events) != 0 {
		t.Fatal(genesis, e)
	}
}
