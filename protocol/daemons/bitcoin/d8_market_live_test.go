package bitcoin_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestLiveD8T05Market(t *testing.T) {
	if os.Getenv("NAXA_D8_T05_MARKET_LIVE") != "1" {
		t.Skip("explicit isolated T05 market admission required")
	}
	if runtime.GOOS != "linux" {
		t.Skip("Linux process-isolated regtest fixture")
	}
	t.Setenv("NAXA_SPOT_PUBLISHER_ID", "d8-t05-publisher")
	t.Setenv("NAXA_SPOT_MARKETS", "100")
	TestLiveD8T02ProjectionPipeline(t)
}
func d8MarketPausePeers(t *testing.T, n *validatorNetwork) func() {
	t.Helper()
	type entry struct {
		node    *voteNode
		process *os.Process
	}
	stopped := []entry{}
	var once sync.Once
	resume := func() {
		once.Do(func() {
			for _, e := range stopped {
				if e.node.process != nil && e.node.process.Process == e.process {
					_ = e.process.Signal(syscall.Signal(18))
				}
			}
		})
	}
	t.Cleanup(resume)
	for _, v := range n.nodes[1:] {
		if v.stopped {
			t.Fatal("market checkpoint peer already stopped")
		}
		if err := v.process.Process.Signal(syscall.Signal(19)); err != nil {
			t.Fatal(err)
		}
		stopped = append(stopped, entry{v, v.process.Process})
	}
	return resume
}
func d8MarketRequest(t *testing.T, n *validatorNetwork, mode, label string, height int64, expected map[string]any) {
	t.Helper()
	if n.d8Indexer == nil {
		t.Fatal("T05 requires its initialized real Indexer")
	}
	config := filepath.Join(n.work, "market-"+label+"-"+mode+".json")
	fixtureJSON(t, config, map[string]any{"driverConfig": filepath.Join(n.work, "indexer-driver.json"), "chain": n.chain, "height": height, "label": label, "expected": expected})
	raw, e := d8Command(t, mode, config).CombinedOutput()
	n.retain("market-"+label+"-"+mode+".json.txt", raw)
	if e != nil {
		t.Fatal("T05 market checkpoint", e, string(raw))
	}
}
func d8MarketCheckpoint(t *testing.T, n *validatorNetwork, label string, height int64, expected map[string]any) {
	t.Helper()
	if label == "trade" {
		d8MarketRequest(t, n, "restart", label, height, nil)
	}
	resume := d8MarketPausePeers(t, n)
	defer resume()
	if height == 0 {
		height = n.height(n.nodes[0])
	}
	d8MarketRequest(t, n, "checkpoint", label, height, expected)
}
func d8MarketShortProbes(t *testing.T, n *validatorNetwork, buyer *voteNode, epoch uint64) {
	t.Helper()
	place := func(client string, expiry int64) {
		args := []string{"tx", "clob", "place-spot-order", buyer.owner, "2", client, "100", "1", "1000", "500", strconv.FormatInt(expiry, 10), "1000", "--order-epoch", fmt.Sprint(epoch)}
		hash := n.broadcast(n.nodes[0], buyer, args)
		n.retain("market-short-"+client+".json.txt", mustJSON(t, map[string]any{"args": args, "txhash": hash, "checkTxOnly": true, "expiry": expiry}))
	}
	expected := map[string]any{"bids": []map[string]string{{"subticks": "500", "quantums": "1000"}}, "asks": []any{}}
	empty := map[string]any{"bids": []any{}, "asks": []any{}}
	func() {
		resume := d8MarketPausePeers(t, n)
		defer resume()
		expiry := n.height(n.nodes[0]) + 20
		place("9001", expiry)
		d8MarketRequest(t, n, "checkpoint", "short-open", n.height(n.nodes[0]), expected)
		n.broadcast(n.nodes[0], buyer, []string{"tx", "clob", "cancel-spot-order", buyer.owner, "2", "9001", "100", strconv.FormatInt(expiry, 10)})
		d8MarketRequest(t, n, "checkpoint", "short-cancelled", n.height(n.nodes[0]), empty)
	}()
	expiry := int64(0)
	func() {
		resume := d8MarketPausePeers(t, n)
		defer resume()
		expiry = n.height(n.nodes[0]) + 20
		place("9002", expiry)
		d8MarketRequest(t, n, "checkpoint", "short-expiry-open", n.height(n.nodes[0]), expected)
	}()
	eventually(t, 60*time.Second, func() bool { return n.height(n.nodes[0]) > expiry })
	d8MarketCheckpoint(t, n, "short-expired", n.height(n.nodes[0]), empty)
}
