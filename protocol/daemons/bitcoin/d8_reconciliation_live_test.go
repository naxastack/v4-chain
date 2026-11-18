package bitcoin_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	querytypes "github.com/cosmos/cosmos-sdk/types/query"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/ledgeraudit"
	assettypes "github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

const t04Live = "NAXA_D8_T04_RECONCILIATION_LIVE"

var d8AuditSequence uint64

type d8AuditEnvelope struct {
	RunID    string `json:"runId"`
	Sequence string `json:"sequence"`
	Height   string `json:"height"`
	Status   string `json:"status"`
	Error    string `json:"error"`
}

type d8AuditNodeMaterial struct {
	RunID           string                     `json:"runId"`
	Sequence        string                     `json:"sequence"`
	Height          string                     `json:"height"`
	Label           string                     `json:"label"`
	LedgerFile      string                     `json:"ledgerFile"`
	CoreBlocksFile  string                     `json:"coreBlocksFile"`
	AccountPages    []json.RawMessage          `json:"accountPages"`
	Epochs          map[string]json.RawMessage `json:"epochs"`
	Orders          json.RawMessage            `json:"orders"`
	OrderViews      map[string]json.RawMessage `json:"orderViews"`
	Assets          json.RawMessage            `json:"assets"`
	Policies        json.RawMessage            `json:"policies"`
	Market          json.RawMessage            `json:"market"`
	Status          json.RawMessage            `json:"status"`
	BlockHashH      string                     `json:"blockHashH"`
	BitcoinBestHash string                     `json:"bitcoinBestHash"`
}

func TestD8AuditMaterialJSONObjects(t *testing.T) {
	raw, e := json.Marshal(d8AuditNodeMaterial{Assets: json.RawMessage(`{"asset":[{"id":2}]}`), Policies: json.RawMessage(`{"policies":[]}`)})
	if e != nil {
		t.Fatal(e)
	}
	var out map[string]any
	if e = json.Unmarshal(raw, &out); e != nil {
		t.Fatal(e)
	}
	if _, ok := out["assets"].(map[string]any); !ok {
		t.Fatal("asset query serialized as binary rather than a JSON object", string(raw))
	}
}

func d8ValidateAuditMessage(raw []byte, run, sequence string) (d8AuditEnvelope, error) {
	var m d8AuditEnvelope
	if len(raw) > 1<<20 {
		return m, fmt.Errorf("checkpoint message budget")
	}
	if e := json.Unmarshal(raw, &m); e != nil {
		return m, e
	}
	if m.RunID != run || m.Sequence != sequence {
		return m, fmt.Errorf("checkpoint identity mismatch")
	}
	if m.Error != "" || m.Status == "FAIL" {
		return m, fmt.Errorf("checkpoint failed: %s", m.Error)
	}
	if m.Height != "" {
		h, e := strconv.ParseUint(m.Height, 10, 64)
		if e != nil || h == 0 {
			return m, fmt.Errorf("checkpoint height")
		}
	}
	return m, nil
}
func TestD8AuditCheckpointIdentity(t *testing.T) {
	for _, raw := range []string{`{"runId":"old","sequence":"1"}`, `{"runId":"run","sequence":"0"}`, `{"runId":"run","sequence":"1","height":"0"}`, `{"runId":"run","sequence":"1","status":"FAIL","error":"bad"}`} {
		if _, e := d8ValidateAuditMessage([]byte(raw), "run", "1"); e == nil {
			t.Fatal("invalid message accepted", raw)
		}
	}
	if _, e := d8ValidateAuditMessage([]byte(`{"runId":"run","sequence":"1","height":"9"}`), "run", "1"); e != nil {
		t.Fatal(e)
	}
}
func TestLiveD8T04Reconciliation(t *testing.T) {
	if os.Getenv(t04Live) != "1" {
		t.Skip("explicit isolated T04 admission required")
	}
	t.Setenv("NAXA_D8_INDEXER_LIVE", "1")
	t.Setenv(t07Live, "1")
	TestLiveD8T02ProjectionPipeline(t)
}
func d8AuditMessage(t *testing.T, path string, value any) {
	t.Helper()
	raw, e := json.Marshal(value)
	if e != nil {
		t.Fatal(e)
	}
	temp := path + ".tmp"
	if e = os.WriteFile(temp, raw, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.Rename(temp, path); e != nil {
		t.Fatal(e)
	}
}
func d8AuditCheckpoint(t *testing.T, n *validatorNetwork, label string, minHeight, supply, locked int64) {
	t.Helper()
	if os.Getenv(t04Live) != "1" {
		return
	}
	if n.d8Indexer == nil {
		t.Fatal("T04 requires its initialized Indexer driver")
	}
	if minHeight == 0 {
		minHeight = n.height(n.nodes[0]) - 1
	}
	d8AuditSequence++
	seq := strconv.FormatUint(d8AuditSequence, 10)
	dir := filepath.Join(n.work, "t04")
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	d8AuditMessage(t, filepath.Join(dir, "request.json"), map[string]any{"runId": n.chain, "sequence": seq, "label": label, "minHeight": strconv.FormatInt(minHeight, 10)})
	wait := func(name string) d8AuditEnvelope {
		var result d8AuditEnvelope
		eventually(t, 300*time.Second, func() bool {
			raw, e := os.ReadFile(filepath.Join(dir, name))
			if os.IsNotExist(e) {
				return false
			}
			if e != nil {
				t.Fatal(e)
			}
			var identity d8AuditEnvelope
			if e = json.Unmarshal(raw, &identity); e != nil {
				t.Fatal(e)
			}
			if identity.RunID != n.chain || identity.Sequence != seq {
				return false
			}
			result, e = d8ValidateAuditMessage(raw, n.chain, seq)
			if e != nil {
				t.Fatal(e)
			}
			return true
		})
		return result
	}
	ack := wait("projection-ack-" + seq + ".json")
	h, e := strconv.ParseInt(ack.Height, 10, 64)
	if e != nil || h < minHeight {
		t.Fatal("invalid audit height", ack, e)
	}
	node := n.nodes[0]
	query := func(module string, args ...string) json.RawMessage {
		cmd := append([]string{"query", module}, args...)
		cmd = append(cmd, "--node", "tcp://127.0.0.1:"+node.rpc, "--height", ack.Height, "--output", "json")
		raw := cli(t, n.bin, cmd...)
		if !json.Valid(raw) {
			t.Fatal("invalid query JSON", module, args)
		}
		return json.RawMessage(raw)
	}
	var accountPages []json.RawMessage
	var accounts []struct {
		ID struct {
			Owner  string
			Number uint32
		}
		AssetPositions []struct {
			AssetID uint32 `json:"asset_id"`
		}
	}
	key := ""
	for {
		args := []string{"list-subaccount", "--limit", "100"}
		if key != "" {
			args = append(args, "--page-key", key)
		}
		raw := query("subaccounts", args...)
		accountPages = append(accountPages, raw)
		var page struct {
			Subaccount []struct {
				ID struct {
					Owner  string
					Number uint32
				}
				AssetPositions []struct {
					AssetID uint32 `json:"asset_id"`
				} `json:"asset_positions"`
			} `json:"subaccount"`
			Pagination struct {
				NextKey string `json:"next_key"`
			} `json:"pagination"`
		}
		if e = json.Unmarshal(raw, &page); e != nil {
			t.Fatal(e)
		}
		for _, a := range page.Subaccount {
			accounts = append(accounts, struct {
				ID struct {
					Owner  string
					Number uint32
				}
				AssetPositions []struct {
					AssetID uint32 `json:"asset_id"`
				}
			}{ID: a.ID, AssetPositions: a.AssetPositions})
		}
		if len(accountPages) > 1000 {
			t.Fatal("account pagination budget")
		}
		key = page.Pagination.NextKey
		if key == "" {
			break
		}
	}
	epochs := map[string]json.RawMessage{}
	for _, a := range accounts {
		for _, asset := range a.AssetPositions {
			id := fmt.Sprintf("%s/%d/%d", a.ID.Owner, a.ID.Number, asset.AssetID)
			epochs[id] = query("subaccounts", "spot-order-epoch", a.ID.Owner, strconv.FormatUint(uint64(a.ID.Number), 10), strconv.FormatUint(uint64(asset.AssetID), 10))
		}
	}

	// Epochs survive removal of a zero position; query both fixture assets for every stored account.
	for _, a := range accounts {
		for _, asset := range []uint32{0, 2} {
			id := fmt.Sprintf("%s/%d/%d", a.ID.Owner, a.ID.Number, asset)
			if _, ok := epochs[id]; !ok {
				epochs[id] = query("subaccounts", "spot-order-epoch", a.ID.Owner, strconv.FormatUint(uint64(a.ID.Number), 10), strconv.FormatUint(uint64(asset), 10))
			}
		}
	}

	var block struct {
		Result struct {
			BlockID struct {
				Hash string `json:"hash"`
			} `json:"block_id"`
		}
	}
	if e = rpcJSON(node.rpc, fmt.Sprintf("/block?height=%d", h), &block); e != nil {
		t.Fatal(e)
	}
	orders := query("clob", "spot-stateful-orders", "100", "--limit", "100")

	var orderPage struct {
		OrderIDs []struct {
			SubaccountID struct {
				Owner  string
				Number uint32
			} `json:"subaccount_id"`
			ClientID   uint32 `json:"client_id"`
			ClobPairID uint32 `json:"clob_pair_id"`
			Flags      uint32 `json:"order_flags"`
		} `json:"order_ids"`
		Pagination struct {
			NextKey string `json:"next_key"`
		} `json:"pagination"`
	}
	if e = json.Unmarshal(orders, &orderPage); e != nil {
		t.Fatal(e)
	}
	if orderPage.Pagination.NextKey != "" {
		t.Fatal("fixture order list exceeds its declared 100-order scope")
	}
	orderViews := map[string]json.RawMessage{}
	for _, id := range orderPage.OrderIDs {
		args := []string{"stateful-order", id.SubaccountID.Owner, strconv.FormatUint(uint64(id.SubaccountID.Number), 10), strconv.FormatUint(uint64(id.ClientID), 10), strconv.FormatUint(uint64(id.ClobPairID), 10), strconv.FormatUint(uint64(id.Flags), 10)}
		key := fmt.Sprintf("%s/%d/%d/%d/%d", id.SubaccountID.Owner, id.SubaccountID.Number, id.ClientID, id.ClobPairID, id.Flags)
		orderViews[key] = query("clob", args...)
	}
	assetContext, cancelAssets := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelAssets()
	assetContext = metadata.AppendToOutgoingContext(assetContext, "x-cosmos-block-height", ack.Height)
	assetConn, err := grpc.DialContext(assetContext, "127.0.0.1:"+node.grpc, grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithBlock())
	if err != nil {
		t.Fatal("fixed-height asset connection", err)
	}
	defer assetConn.Close()
	var assetHeaders metadata.MD
	assetResponse, err := assettypes.NewQueryClient(assetConn).AllAssets(assetContext, &assettypes.QueryAllAssetsRequest{Pagination: &querytypes.PageRequest{Limit: 100}}, grpc.Header(&assetHeaders))
	if err != nil {
		t.Fatal("fixed-height AllAssets", err)
	}
	returnedHeight := assetHeaders.Get("x-cosmos-block-height")
	if len(returnedHeight) != 1 || returnedHeight[0] != ack.Height {
		t.Fatal("asset response height mismatch", returnedHeight, ack.Height)
	}
	if len(assetResponse.Asset) > 100 {
		t.Fatal("isolated asset directory budget")
	}
	var policyHeaders metadata.MD
	policyResponse, err := assettypes.NewQueryClient(assetConn).AllAssetPolicies(assetContext, &assettypes.QueryAllAssetPoliciesRequest{}, grpc.Header(&policyHeaders))
	if err != nil {
		t.Fatal("fixed-height asset policies", err)
	}
	policyHeights := policyHeaders.Get("x-cosmos-block-height")
	if len(policyHeights) != 1 || policyHeights[0] != ack.Height {
		t.Fatal("asset policy height mismatch", policyHeights)
	}
	policies, err := json.Marshal(policyResponse)
	if err != nil {
		t.Fatal(err)
	}

	assets, err := json.Marshal(assetResponse)
	if err != nil {
		t.Fatal(err)
	}

	market := query("clob", "show-clob-pair", "100")
	status := query("btcbridge", "status")
	t.Setenv("NAXA_D8_T04_NESTED", "1")
	t07Checkpoint(t, n, label, h, supply, locked)
	t.Setenv("NAXA_D8_T04_NESTED", "")
	ledger := filepath.Join(n.work, "t07-"+label+".jsonl")
	scanner := bufio.NewScanner(bytes.NewReader(mustRead(t, ledger)))
	if !scanner.Scan() {
		t.Fatal("missing ledger header")
	}
	var envelope struct{ Value ledgeraudit.Header }
	if e = json.Unmarshal(scanner.Bytes(), &envelope); e != nil {
		t.Fatal(e)
	}
	if envelope.Value.Height != uint64(h) {
		t.Fatal("ledger H mismatch")
	}
	if envelope.Value.TipHeight > 1000 {
		t.Fatal("Bitcoin block prefix budget")
	}
	var blocks []json.RawMessage
	best := string(n.coreCall("getbestblockhash"))
	for i := uint32(0); i <= envelope.Value.TipHeight; i++ {
		hash := string(n.coreCall("getblockhash", strconv.FormatUint(uint64(i), 10)))
		blocks = append(blocks, json.RawMessage(n.coreCall("getblock", hash, "2")))
		if i == envelope.Value.TipHeight && hash != envelope.Value.TipHash {
			t.Fatal("Core prefix does not match committed Bitcoin tip")
		}
	}
	if best != string(n.coreCall("getbestblockhash")) {
		t.Fatal("Bitcoin changed during fixed view")
	}
	blocksFile := filepath.Join(dir, "blocks-"+seq+".json")
	fixtureJSON(t, blocksFile, blocks)
	material := d8AuditNodeMaterial{RunID: n.chain, Sequence: seq, Height: ack.Height, Label: label, LedgerFile: ledger, CoreBlocksFile: blocksFile, AccountPages: accountPages, Epochs: epochs, Orders: orders, OrderViews: orderViews, Assets: json.RawMessage(assets), Policies: json.RawMessage(policies), Market: market, Status: status, BlockHashH: block.Result.BlockID.Hash, BitcoinBestHash: best}
	n.retain("t04-node-material-"+seq+".json.txt", mustJSON(t, material))
	n.retain("t04-core-blocks-"+seq+".json.txt", mustRead(t, blocksFile))
	d8AuditMessage(t, filepath.Join(dir, "node-material-ready-"+seq+".json"), material)
	done := wait("capture-complete-" + seq + ".json")
	if done.Status != "PASS" {
		t.Fatal("T04 comparison did not pass", done)
	}
	d8AuditMessage(t, filepath.Join(dir, "resume-"+seq+".json"), map[string]any{"runId": n.chain, "sequence": seq, "height": ack.Height})
	t.Logf("D8_T04_CHECKPOINT_PASS sequence=%s label=%s H=%s", seq, label, ack.Height)
}
