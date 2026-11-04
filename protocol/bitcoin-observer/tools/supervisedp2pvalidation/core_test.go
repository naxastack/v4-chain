package p2p

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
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

func startCore(t *testing.T, connect string, extra ...string) coreFixture {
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
	args = append(args, extra...)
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
	root := os.Getenv("D12_P2P_STATE")
	if os.Getenv("NAXA_CORE_BIN") == "" || root == "" {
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
	state, err := os.MkdirTemp(root, "p2p-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(state) })
	binary := filepath.Join(t.TempDir(), "bitcoin-p2p-source-demo")
	build := exec.Command("/usr/local/go/bin/go", "build", "-mod=readonly", "-o", binary, ".")
	build.Dir = "source-process-demo"
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build helper: %v %s", err, out)
	}
	if err := os.Chmod(binary, 0700); err != nil {
		t.Fatal(err)
	}
	cfg := Config{Binary: binary, StateRoot: root, StateName: filepath.Base(state), Peers: []string{a.peer, b.peer}}
	for attempt := 0; attempt < 2; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		svc, err := Open(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = svc.Close() })
		// Core fixture cleanup is independent; bound the test globally as well.
		if err := svc.WaitHeight(ctx, 102); err != nil {
			t.Fatal(err)
		}
		h, err := svc.Hash(ctx, 102)
		if err != nil || h != *hash {
			t.Fatal("wrong P2P position", h, err)
		}
		limits, err := exec.Command("systemctl", "--user", "show", svc.unit, "-p", "MemoryMax", "-p", "MemorySwapMax", "-p", "TasksMax").CombinedOutput()
		if err != nil || !bytes.Contains(limits, []byte("MemoryMax=536870912")) || !bytes.Contains(limits, []byte("MemorySwapMax=0")) {
			t.Fatalf("missing kernel limits: %s %v", limits, err)
		}
		t.Logf("enforced limits: %s", limits)
		block, err := svc.Block(ctx, *hash)
		if err != nil {
			svc.Close()
			t.Fatal(err)
		}
		if !bytes.Equal(raw, block) {
			svc.Close()
			t.Fatal("P2P/RPC witness serialization differs")
		}
		_, ids, err := scan.InspectBlock(block, *hash)
		if err != nil || len(ids) != 2 {
			t.Fatal(ids, err)
		}
		var decoded wire.MsgBlock
		if err := decoded.Deserialize(bytes.NewReader(block)); err != nil {
			t.Fatal(err)
		}
		witness := false
		for _, in := range decoded.Transactions[1].TxIn {
			witness = witness || len(in.Witness) > 0
		}
		if !witness {
			t.Fatal("missing witness fixture")
		}
		genesis := *chaincfg.RegressionNetParams.GenesisHash
		controls := [][]byte{decoded.Transactions[1].TxOut[0].PkScript}
		index, err := registry.NewIndex("naxa-test", registry.Page{
			Snapshot: registry.Ref{ChainID: "naxa-test", Network: "regtest", Genesis: genesis[:], Height: 1, BlockID: bytes.Repeat([]byte{1}, 32), Digest: bytes.Repeat([]byte{2}, 32), ControlDigest: registry.Digest(genesis[:], controls)},
			Controls: controls, Anchor: registry.Point{Hash: genesis[:]}, Tip: registry.Point{Height: 102, Hash: hash[:]},
		})
		if err != nil {
			t.Fatal(err)
		}
		parent, err := svc.Hash(ctx, 101)
		if err != nil {
			t.Fatal(err)
		}
		result, err := scan.Read(ctx, svc, index, scan.DefaultConfig(), 102, &parent)
		if err != nil || result == nil || len(result.Events) == 0 {
			t.Fatal("P2P to existing scan pipeline", err)
		}
		loc, err := svc.LocateBefore(ctx, ids[1], 103, 1)
		if err != nil || loc.Height != 102 || loc.BlockHash != *hash {
			t.Fatal("history bridge", loc, err)
		}
		t.Logf("attempt=%d height=102 bytes=%d P2P bytes and old decoder/history agree", attempt, len(raw))
		if _, err := Open(ctx, cfg); err == nil {
			t.Fatal("concurrent state mount owner accepted")
		}
		if err := svc.Close(); err != nil {
			t.Fatal(err)
		}
	}
	// Reopen the persisted headers with empty block caches and no live peers.
	a.must(t, "setnetworkactive", "false")
	b.must(t, "setnetworkactive", "false")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	blocked, err := Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = blocked.Close() })
	requestCtx, requestCancel := context.WithTimeout(ctx, 200*time.Millisecond)
	_, err = blocked.Block(requestCtx, *hash)
	requestCancel()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("missing peer cancellation: %v", err)
	}
	if err := blocked.Close(); err != nil {
		t.Fatal(err)
	}
	// A new process may use the directory only after the old unit was reaped.
	a.must(t, "setnetworkactive", "true")
	b.must(t, "setnetworkactive", "true")
	recovered, err := Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := recovered.Block(ctx, *hash); err != nil {
		recovered.Close()
		t.Fatal(err)
	}
	if err := recovered.Close(); err != nil {
		t.Fatal(err)
	}
	// A real peer without CF service must not satisfy the transport readiness gate.
	c := startCore(t, "", "-peerblockfilters=0")
	c.must(t, "createwallet", "no-filter")
	c.must(t, "generatetoaddress", "1", string(c.must(t, "getnewaddress")))
	missingState, err := os.MkdirTemp(root, "p2p-no-cf-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(missingState) })
	missing, err := Open(context.Background(), Config{Binary: binary, StateRoot: root, StateName: filepath.Base(missingState), Peers: []string{c.peer}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = missing.Close() })
	notReady, cancelReady := context.WithTimeout(context.Background(), time.Second)
	err = missing.WaitHeight(notReady, 1)
	cancelReady()
	if err == nil {
		t.Fatal("missing CF peer reported ready")
	}
	if err := missing.Close(); err != nil {
		t.Fatal(err)
	}
}
