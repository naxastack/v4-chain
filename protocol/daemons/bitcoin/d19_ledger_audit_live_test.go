package bitcoin_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/ledgeraudit"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

const t07Live = "NAXA_D19_T07_LEDGER_AUDIT_LIVE"

func t07PaymentBlock(call func(...string) []byte, blocks []string, txid chainhash.Hash) (string, error) {
	if len(blocks) == 0 || len(blocks) > 128 {
		return "", fmt.Errorf("invalid bounded payment block range")
	}
	for _, hash := range blocks {
		var block struct {
			Tx []string `json:"tx"`
		}
		if err := json.Unmarshal(call("getblock", hash, "1"), &block); err != nil {
			return "", err
		}
		for _, id := range block.Tx {
			if id == txid.String() {
				return hash, nil
			}
		}
	}
	return "", fmt.Errorf("payment absent from replacement branch")
}

func TestLiveD19LedgerAudit(t *testing.T) {
	if os.Getenv(t07Live) != "1" {
		t.Skip("explicit isolated T07 ledger audit admission required")
	}
	t.Setenv(t06Live, "1")
	TestLiveD19TradeAndAutoBroadcast(t)
}

func t07SettlementReorg(t *testing.T, n *validatorNetwork, oldArgs []string, miner string, txid chainhash.Hash) {
	t.Helper()
	if os.Getenv(t07Live) != "1" {
		return
	}
	n.coreCall("invalidateblock", oldArgs[2])
	var blocks []string
	if e := json.Unmarshal(n.coreCall("generatetoaddress", "4", miner), &blocks); e != nil || len(blocks) != 4 {
		t.Fatal("T07 fork mining", e)
	}
	batch := []string{"submit-headers"}
	for _, block := range blocks {
		batch = append(batch, string(n.coreCall("getblockheader", block, "false")))
	}
	requireD15Success(t, submitD15(t, n, n.nodes[2], batch...))
	var summary btc.QueryReserveSummaryResponse
	eventually(t, 60*time.Second, func() bool {
		queryD15Proto(t, n, n.nodes[0], 0, &summary, "reserve-summary")
		return !summary.Reconciling && summary.Paused && summary.ReserveSat == 7000 && summary.SupplySat == 14000 && summary.DeficitSat == 7000
	})
	readyHeight := n.height(n.nodes[0])
	eventually(t, 30*time.Second, func() bool { return n.height(n.nodes[0]) >= readyHeight+2 })
	water := n.height(n.nodes[0]) - 1
	t07Checkpoint(t, n, "displaced", water, 14000, 0)
	bad := submitD15(t, n, n.nodes[2], oldArgs...)
	if bad.Code == 0 {
		t.Fatal("orphan payment evidence accepted")
	}
	n.retain("t07-orphan-payment-rejected.json.txt", mustJSON(t, bad))
	paymentBlock, err := t07PaymentBlock(n.coreCall, blocks, txid)
	if err != nil {
		t.Fatal("payment not re-included", err)
	}
	if paymentBlock == oldArgs[2] {
		t.Fatal("payment position did not change")
	}
	raw, e := hex.DecodeString(string(n.coreCall("getblock", paymentBlock, "0")))
	if e != nil {
		t.Fatal(e)
	}
	var block wire.MsgBlock
	if e = block.Deserialize(bytes.NewReader(raw)); e != nil {
		t.Fatal(e)
	}
	index, siblings := settlementMerklePath(t, &block, txid)
	args := []string{"submit-withdrawal-payment", oldArgs[1], paymentBlock, strconv.Itoa(index), oldArgs[4]}
	for _, h := range siblings {
		args = append(args, h.String())
	}
	result := submitD15(t, n, n.nodes[2], args...)
	requireD15Success(t, result)
	t07Checkpoint(t, n, "restored", result.Height, 14000, 0)
	queryD15Proto(t, n, n.nodes[0], result.Height, &summary, "reserve-summary")
	if summary.ReserveSat != 14000 || summary.SupplySat != 14000 || summary.Paused || summary.DeficitSat != 0 {
		t.Fatal("same-payment restoration mismatch", summary)
	}
	t.Log("D19_T07_REORG_RESTORED same_txid=true no_refund=true no_second_burn=true")
}

// Queries are retained as comparisons. The verifier reads only the raw export.
func t07Checkpoint(t *testing.T, n *validatorNetwork, label string, height int64, supply, locked int64) {
	t.Helper()
	if os.Getenv("NAXA_D8_T05_MARKET_LIVE") == "1" {
		d8MarketCheckpoint(t, n, label, height, nil)
		return
	}
	if os.Getenv(t04Live) == "1" && os.Getenv("NAXA_D8_T04_NESTED") != "1" {
		d8AuditCheckpoint(t, n, label, height, supply, locked)
		return
	}
	if os.Getenv(t07Live) != "1" {
		return
	}
	node := n.nodes[0]
	if height == 0 {
		height = n.height(node) - 1
	}
	eventually(t, 30*time.Second, func() bool { return n.height(node) > height })
	var block struct {
		Result struct {
			Block struct {
				Header struct {
					AppHash string `json:"app_hash"`
				}
			}
		}
	}
	if e := rpcJSON(node.rpc, fmt.Sprintf("/block?height=%d", height+1), &block); e != nil {
		t.Fatal(e)
	}
	if block.Result.Block.Header.AppHash == "" {
		t.Fatal("missing next-header committed app hash")
	}
	var claimed btc.QueryReserveSummaryResponse
	queryD15Proto(t, n, node, height, &claimed, "reserve-summary")
	n.retain("t07-"+label+"-query.json.txt", mustJSON(t, claimed))
	n.stop(node)
	defer func() {
		if node.stopped {
			t07RestartAndWait(t, n, node)
		}
	}()
	file := filepath.Join(n.work, "t07-"+label+".jsonl")
	run := func(args ...string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, n.bin, args...)
		out, e := cmd.CombinedOutput()
		n.retain("t07-"+label+"-"+args[0]+".txt", []byte(fmt.Sprintf("COMMAND %q\nEXIT %v\n%s", cmd.Args, e, out)))
		if e != nil {
			t.Fatalf("T07 %s: %v\n%s", label, e, out)
		}
		return out
	}
	run("export-btc-ledger-audit", "--home", node.home, "--height", strconv.FormatInt(height, 10), "--output", file)
	raw, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	n.retain("t07-"+label+"-raw.jsonl.txt", raw)
	report, e := ledgeraudit.ReadAndAudit(bytes.NewReader(raw))
	if e != nil {
		t.Fatal("independent audit", label, e)
	}
	cli := run("verify-btc-ledger-audit", file)
	var actual ledgeraudit.Report
	if e = json.Unmarshal(cli, &actual); e != nil {
		t.Fatalf("invalid verifier JSON: %v %s", e, cli)
	}
	if report.Height != uint64(height) || !strings.EqualFold(report.AppHash, block.Result.Block.Header.AppHash) || report.SupplySat != supply || report.LockedSat != locked || actual.SupplySat != report.SupplySat || actual.AppHash != report.AppHash {
		t.Fatalf("T07 waterline mismatch %s: %+v header=%s", label, report, block.Result.Block.Header.AppHash)
	}
	if uint64(report.ReserveSat) != claimed.ReserveSat || uint64(report.SupplySat) != claimed.SupplySat || uint64(report.UnissuedSat) != claimed.UnissuedSat || uint64(report.DeficitSat) != claimed.DeficitSat || report.Paused != claimed.Paused {
		t.Fatal("independent audit/query mismatch", label, report, claimed)
	}
	n.retain("t07-"+label+"-report.json.txt", mustJSON(t, report))
	if label == "displaced" && (report.ReserveSat != 7000 || report.DeficitSat != 7000 || !report.Paused) {
		t.Fatal("displaced checkpoint did not capture the deficit", report)
	}
	if label == "restored" && (report.ReserveSat != 14000 || report.DeficitSat != 0 || report.Paused) {
		t.Fatal("restored checkpoint is not healthy", report)
	}
	t.Logf("D19_T07_FIXED_AUDIT label=%s H=%d R=%d S=%d U=%d locked=%d apphash=%s", label, height, report.ReserveSat, report.SupplySat, report.UnissuedSat, report.LockedSat, report.AppHash)
}

func t07RestartAndWait(t *testing.T, n *validatorNetwork, node *voteNode) {
	t.Helper()
	n.start(node, true)
	eventually(t, 30*time.Second, func() bool { return n.height(node) > 0 })
	restored := n.height(node)
	target := restored + 2
	for _, peer := range n.nodes {
		if peer != node && !peer.stopped {
			if h := n.height(peer); h > target {
				target = h
			}
		}
	}
	eventually(t, 90*time.Second, func() bool { return n.height(node) >= target })
	t.Logf("D19_T07_AUDIT_RESTART_READY restored=%d required=%d current=%d", restored, target, n.height(node))
}
