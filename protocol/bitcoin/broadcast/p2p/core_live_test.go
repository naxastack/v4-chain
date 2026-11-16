package p2p

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
)

func TestLiveBroadcastToBitcoinCore(t *testing.T) {
	if os.Getenv("NAXA_BROADCAST_CORE_LIVE") != "1" {
		t.Skip("explicit isolated Core P2P admission required")
	}
	bin := os.Getenv("NAXA_CORE_BIN")
	if !filepath.IsAbs(bin) {
		t.Fatal("explicit Core binary directory required")
	}
	dir := t.TempDir()
	port := func() string {
		l, e := net.Listen("tcp", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		defer l.Close()
		return fmt.Sprint(l.Addr().(*net.TCPAddr).Port)
	}
	p2pPort, rpcPort := port(), port()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	process := exec.CommandContext(ctx, filepath.Join(bin, "bitcoind"), "-regtest", "-datadir="+dir, "-server=1", "-listen=1", "-bind=127.0.0.1:"+p2pPort, "-port="+p2pPort, "-rpcport="+rpcPort, "-rpcbind=127.0.0.1", "-connect=0", "-discover=0", "-dnsseed=0", "-upnp=0", "-natpmp=0", "-dbcache=16")
	log, e := os.Create(filepath.Join(dir, "core.log"))
	if e != nil {
		t.Fatal(e)
	}
	defer log.Close()
	process.Stdout = log
	process.Stderr = log
	if e = process.Start(); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { done <- process.Wait() }()
	call := func(args ...string) ([]byte, error) {
		c, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		return exec.CommandContext(c, filepath.Join(bin, "bitcoin-cli"), append([]string{"-regtest", "-datadir=" + dir, "-rpcport=" + rpcPort, "-rpcconnect=127.0.0.1"}, args...)...).CombinedOutput()
	}
	defer func() {
		_, _ = call("stop")
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			cancel()
			<-done
		}
	}()
	deadline := time.Now().Add(15 * time.Second)
	for {
		if _, e = call("getblockchaininfo"); e == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Core startup", e)
		}
		time.Sleep(100 * time.Millisecond)
	}
	rpc := func(args ...string) []byte {
		raw, e := call(args...)
		if e != nil {
			t.Fatalf("Core %s: %v %s", args[0], e, raw)
		}
		return bytes.TrimSpace(raw)
	}
	rpc("createwallet", "broadcast-admission")
	miner := string(rpc("getnewaddress", "miner", "bech32m"))
	rpc("generatetoaddress", "101", miner)
	destination := string(rpc("getnewaddress", "payee", "bech32m"))
	outputs, _ := json.Marshal([]map[string]float64{{destination: 0.001}})
	raw := rpc("createrawtransaction", "[]", string(outputs))
	options, _ := json.Marshal(map[string]int{"fee_rate": 1})
	var funded struct{ Hex string }
	if e = json.Unmarshal(rpc("fundrawtransaction", string(raw), string(options)), &funded); e != nil {
		t.Fatal(e)
	}
	var signed struct {
		Hex      string
		Complete bool
	}
	if e = json.Unmarshal(rpc("signrawtransactionwithwallet", funded.Hex), &signed); e != nil || !signed.Complete {
		t.Fatal("Core signing", e)
	}
	tx, e := hex.DecodeString(signed.Hex)
	if e != nil {
		t.Fatal(e)
	}
	var initial []string
	if e = json.Unmarshal(rpc("getrawmempool"), &initial); e != nil || len(initial) != 0 {
		t.Fatal("unexpected preexisting mempool", e)
	}
	sender, e := NewSender([]string{"127.0.0.1:" + p2pPort}, &chaincfg.RegressionNetParams)
	if e != nil {
		t.Fatal(e)
	}
	defer sender.Close(context.Background())
	out, e := sender.Submit(context.Background(), tx)
	if e != nil || out.Class != "written" {
		t.Fatal("P2P write", out, e)
	}
	deadline = time.Now().Add(10 * time.Second)
	for {
		if raw, e = call("getmempoolentry", out.TxID.String()); e == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Core did not accept written transaction: %v %s", e, raw)
		}
		time.Sleep(100 * time.Millisecond)
	}
	var mined []string
	if e = json.Unmarshal(rpc("generatetoaddress", "1", miner), &mined); e != nil || len(mined) != 1 {
		t.Fatal("mine payment", e)
	}
	rpc("getrawtransaction", out.TxID.String(), "true", mined[0])
	t.Logf("CORE_P2P_ACCEPTED_AND_MINED txid=%s block=%s no_sendrawtransaction=true", out.TxID, mined[0])
}
