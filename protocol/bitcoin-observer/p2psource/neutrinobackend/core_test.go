package neutrinobackend

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/btcsuite/btclog"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
	"github.com/lightninglabs/neutrino"
)

// Core processes and RPC below are isolated fixtures/reference oracles ONLY.
// Candidate data is fetched exclusively over P2P, in this test's own process.
type coreFixture struct{ dir, bin, peer, rpc string }

func (c coreFixture) call(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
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
func waitFor(t *testing.T, d time.Duration, f func() bool) {
	t.Helper()
	until := time.Now().Add(d)
	for time.Now().Before(until) {
		if f() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("bounded readiness wait expired")
}
func startCore(t *testing.T, connect string) coreFixture {
	t.Helper()
	c := coreFixture{dir: t.TempDir(), bin: os.Getenv("NAXA_CORE_BIN"), peer: unusedPeer(t), rpc: unusedPeer(t)}
	args := []string{"-regtest", "-datadir=" + c.dir, "-server=1", "-listen=1", "-bind=" + c.peer,
		"-port=" + strings.Split(c.peer, ":")[1], "-rpcport=" + strings.Split(c.rpc, ":")[1], "-rpcbind=127.0.0.1",
		"-discover=0", "-dnsseed=0", "-upnp=0", "-natpmp=0", "-blockfilterindex=basic", "-peerblockfilters=1", "-fallbackfee=0.0002", "-keypool=10", "-dbcache=32"}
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
	waitFor(t, 15*time.Second, func() bool { _, e := c.call("getblockcount"); return e == nil })
	return c
}

func TestRealP2PWitnessBytesReopenAndReorg(t *testing.T) {
	if os.Getenv("NAXA_CORE_BIN") == "" {
		t.Skip("requires explicitly configured isolated Core binaries")
	}
	if os.Getenv("NAXA_P2P_DEBUG") == "1" {
		logger := btclog.NewBackend(os.Stderr).Logger("NTRN")
		logger.SetLevel(btclog.LevelDebug)
		neutrino.UseLogger(logger)
	}
	a := startCore(t, "")
	other := startCore(t, a.peer)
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
	waitFor(t, 30*time.Second, func() bool {
		o, e := other.call("getbestblockhash")
		return e == nil && string(bytes.TrimSpace(o)) == hash.String()
	})
	for _, c := range []coreFixture{a, other} {
		waitFor(t, 30*time.Second, func() bool {
			o, e := c.call("getindexinfo")
			return e == nil && bytes.Contains(o, []byte(`"synced": true`))
		})
	}
	raw, err := hex.DecodeString(string(a.must(t, "getblock", hash.String(), "0")))
	if err != nil {
		t.Fatal(err)
	}
	dir := testStateDir(t)
	for attempt := 0; attempt < 2; attempt++ {
		b, err := NewNeutrinoBackend(NeutrinoConfig{StateDir: dir, QuotaRoot: filepath.Dir(dir), Peers: []string{a.peer, other.peer}})
		if err != nil {
			t.Fatal(err)
		}
		s, err := New(context.Background(), b, DefaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		if err = s.WaitHeight(ctx, 102); err != nil {
			cancel()
			t.Fatal(err)
		}
		cancel()
		got, err := s.Block(context.Background(), *hash)
		if err != nil || !bytes.Equal(got, raw) {
			t.Fatal("complete witness bytes differ", err)
		}
		if _, _, err := scan.InspectBlock(got, *hash); err != nil {
			t.Fatal(err)
		}
		var decoded wire.MsgBlock
		if err = decoded.Deserialize(bytes.NewReader(got)); err != nil {
			t.Fatal(err)
		}
		witness := false
		for _, tx := range decoded.Transactions[1:] {
			for _, in := range tx.TxIn {
				witness = witness || len(in.Witness) > 0
			}
		}
		if !witness {
			t.Fatal("fixture contains no witness spend")
		}
		t.Logf("attempt=%d complete witness P2P/RPC equality confirmed before fork test", attempt)
		if attempt == 0 {
			previousID := decoded.Transactions[1].TxIn[0].PreviousOutPoint.Hash
			historyCtx, stopHistory := context.WithTimeout(context.Background(), 60*time.Second)
			located, e := s.LocateBefore(historyCtx, previousID, 102, 1)
			stopHistory()
			if e != nil || located.Height < 0 || located.Height >= 102 {
				t.Fatal("real genesis-prefix prevout lookup", located, e)
			}
			previous, e := s.Block(context.Background(), located.BlockHash)
			if e != nil {
				t.Fatal(e)
			}
			_, ids, e := scan.InspectBlock(previous, located.BlockHash)
			if e != nil {
				t.Fatal(e)
			}
			found := false
			for _, id := range ids {
				found = found || id == previousID
			}
			if !found {
				t.Fatal("located block lacks previous transaction")
			}
			t.Logf("complete genesis-prefix history located real prevout at height=%d", located.Height)
		}
		if attempt == 1 {
			a.must(t, "invalidateblock", hash.String())
			// A new coinbase destination prevents reproducing the exact block
			// just invalidated when wall-clock seconds have not advanced.
			a.must(t, "generatetoaddress", "2", string(a.must(t, "getnewaddress")))
			newHash, err := chainhash.NewHashFromStr(string(a.must(t, "getblockhash", "102")))
			if err != nil {
				t.Fatal(err)
			}
			waitFor(t, 30*time.Second, func() bool { h, e := s.Hash(context.Background(), 102); return e == nil && h == *newHash })
			if *newHash == *hash {
				t.Fatal("fixture did not fork")
			}
			t.Log("real P2P heavier fork changed height 102 hash; no issuance/coverage implied")
			// Prove that fresh data comes from the remaining peer, not cache.
			a.must(t, "stop")
			other.must(t, "generatetoaddress", "2", address)
			var target int64
			if err = json.Unmarshal(other.must(t, "getblockcount"), &target); err != nil {
				t.Fatal(err)
			}
			freshHash, err := chainhash.NewHashFromStr(string(other.must(t, "getbestblockhash")))
			if err != nil {
				t.Fatal(err)
			}
			waitFor(t, 30*time.Second, func() bool {
				o, e := other.call("getindexinfo")
				return e == nil && bytes.Contains(o, []byte(`"synced": true`))
			})
			ready, stop := context.WithTimeout(context.Background(), 30*time.Second)
			if err = s.WaitHeight(ready, target); err != nil {
				stop()
				t.Fatal(err)
			}
			stop()
			fresh, err := s.Block(context.Background(), *freshHash)
			if err != nil {
				t.Fatal(err)
			}
			expected, err := hex.DecodeString(string(other.must(t, "getblock", freshHash.String(), "0")))
			if err != nil || !bytes.Equal(fresh, expected) {
				t.Fatal("remaining peer did not supply fresh complete block", err)
			}
			t.Logf("primary Core stopped; remaining peer supplied new height=%d bytes=%d", target, len(fresh))
		}
		if err = s.Close(); err != nil {
			t.Fatal(err)
		}
		t.Logf("attempt=%d same test PID=%d height=102 bytes=%d P2P equals Core oracle", attempt, os.Getpid(), len(got))
	}
}
