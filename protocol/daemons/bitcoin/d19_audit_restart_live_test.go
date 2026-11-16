package bitcoin_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
)

func TestLiveD19AuditRestartReadiness(t *testing.T) {
	if os.Getenv("NAXA_D19_T07_RESTART_LIVE") != "1" {
		t.Skip("explicit isolated restart readiness admission required")
	}
	t.Setenv("NAXA_D19_WITHDRAWAL_SIGNING_LIVE", "1")
	t.Setenv("NAXA_D13_LIVE_VOTING", "1")
	n := startValidatorNetwork(t, []int64{1, 1, 1})
	eventually(t, 30*time.Second, func() bool { return n.height(n.nodes[0]) >= 3 })
	for _, node := range n.nodes {
		n.stop(node)
	}
	n.start(n.nodes[0], true)
	eventually(t, 30*time.Second, func() bool { return n.height(n.nodes[0]) > 0 })
	restored := n.height(n.nodes[0])
	header := string(n.coreCall("getblockheader", chaincfg.RegressionNetParams.GenesisHash.String(), "false"))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	bad, e := broadcastD15(ctx, n, n.nodes[2], "submit-headers", header)
	cancel()
	if e != nil {
		t.Fatal(e)
	}
	if bad.Code != 4 || !strings.Contains(bad.Log, "account number (0)") {
		t.Fatalf("did not reproduce RPC-ready/CheckTx-zero boundary: %+v", bad)
	}
	n.retain("t07-restart-zero-height-rejection.json.txt", mustJSON(t, bad))
	for _, node := range n.nodes[1:] {
		n.start(node, true)
	}
	eventually(t, 60*time.Second, func() bool { return n.height(n.nodes[0]) >= restored+2 })
	// The node retains invalid transaction hashes in its cache. Use a new
	// harmless SDK memo after readiness, not a replacement Bitcoin payment.
	good := submitD15(t, n, n.nodes[2], "submit-headers", header, "--note", "t07-ready-after-new-block")
	requireD15Success(t, good)
	n.retain("t07-restart-after-new-block-success.json.txt", mustJSON(t, good))
	t.Logf("D19_T07_RESTART_READY_PASS restored=%d ready=%d unchanged_account_number=true", restored, n.height(n.nodes[0]))
}
