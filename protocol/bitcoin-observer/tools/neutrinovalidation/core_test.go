package neutrinovalidation

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chainhash/v2"
)

type coreFixture struct{ dir, bin, peer, rpc string }

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func (c coreFixture) call(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	base := []string{"-regtest", "-datadir=" + c.dir, "-rpcconnect=127.0.0.1", "-rpcport=" + strings.Split(c.rpc, ":")[1]}
	return exec.CommandContext(ctx, filepath.Join(c.bin, "bitcoin-cli"), append(base, args...)...).CombinedOutput()
}

func (c coreFixture) must(t *testing.T, args ...string) []byte {
	t.Helper()
	out, err := c.call(args...)
	if err != nil {
		t.Fatalf("Core %v: %v %s", args, err, out)
	}
	return bytes.TrimSpace(out)
}

func startCore(t *testing.T, connect string) coreFixture {
	t.Helper()
	c := coreFixture{dir: t.TempDir(), bin: os.Getenv("NAXA_CORE_BIN"), peer: freePort(t), rpc: freePort(t)}
	args := []string{"-regtest", "-datadir=" + c.dir, "-server=1", "-listen=1", "-bind=" + c.peer,
		"-port=" + strings.Split(c.peer, ":")[1], "-rpcport=" + strings.Split(c.rpc, ":")[1], "-rpcbind=127.0.0.1",
		"-discover=0", "-dnsseed=0", "-upnp=0", "-natpmp=0", "-blockfilterindex=basic", "-peerblockfilters=1", "-fallbackfee=0.0002"}
	if connect == "" {
		args = append(args, "-connect=0")
	} else {
		args = append(args, "-connect="+connect)
	}
	cmd := exec.Command(filepath.Join(c.bin, "bitcoind"), args...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() {
		_, _ = c.call("stop")
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	})
	until(t, 10*time.Second, func() bool { _, err := c.call("getblockcount"); return err == nil })
	return c
}

func until(t *testing.T, d time.Duration, f func() bool) {
	t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if f() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("bounded readiness wait expired")
}

func TestTwoCorePeersWitnessBlockAndRestart(t *testing.T) {
	if os.Getenv("NAXA_CORE_BIN") == "" {
		t.Skip("requires explicitly configured isolated Core binaries")
	}
	a := startCore(t, "")
	b := startCore(t, a.peer)
	a.must(t, "createwallet", "admission")
	address := string(a.must(t, "getnewaddress"))
	a.must(t, "generatetoaddress", "101", address)
	a.must(t, "sendtoaddress", string(a.must(t, "getnewaddress")), "0.1")
	var hashes []string
	if err := json.Unmarshal(a.must(t, "generatetoaddress", "1", address), &hashes); err != nil {
		t.Fatal(err)
	}
	hash, err := chainhash.NewHashFromStr(hashes[0])
	if err != nil {
		t.Fatal(err)
	}
	until(t, 20*time.Second, func() bool {
		out, err := b.call("getbestblockhash")
		return err == nil && string(bytes.TrimSpace(out)) == hash.String()
	})
	for _, c := range []coreFixture{a, b} {
		until(t, 20*time.Second, func() bool {
			out, err := c.call("getindexinfo")
			return err == nil && bytes.Contains(out, []byte(`"synced": true`))
		})
	}
	raw, err := hex.DecodeString(string(a.must(t, "getblock", hash.String(), "0")))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for attempt := 0; attempt < 2; attempt++ {
		svc, closeService, err := openService(dir, []string{a.peer, b.peer})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = closeService() })
		// Core fixture cleanup is independent; bound the test globally as well.
		until(t, 30*time.Second, func() bool { h, err := svc.GetBlockHash(102); return err == nil && *h == *hash && svc.IsCurrent() })
		block, err := svc.GetBlock(*hash)
		if err != nil {
			closeService()
			t.Fatal(err)
		}
		var encoded bytes.Buffer
		if err := block.MsgBlock().Serialize(&encoded); err != nil {
			closeService()
			t.Fatal(err)
		}
		if !bytes.Equal(raw, encoded.Bytes()) {
			closeService()
			t.Fatal("P2P/RPC witness serialization differs")
		}
		witness := false
		for _, tx := range block.MsgBlock().Transactions[1:] {
			for _, in := range tx.TxIn {
				witness = witness || len(in.Witness) > 0
			}
		}
		if !witness {
			closeService()
			t.Fatal("fixture did not contain a witness spend")
		}
		t.Logf("attempt=%d height=102 tx=%d bytes=%d P2P bytes equal Core reference", attempt, len(block.MsgBlock().Transactions), len(raw))
		if err := closeService(); err != nil {
			t.Fatal(err)
		}
	}
}
