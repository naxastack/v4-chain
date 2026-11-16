package bitcoin_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

// A start-block fork before funding must not disable any registered address.
func runD19ScanStartReorg(t *testing.T, n *validatorNetwork, miner string) {
	t.Helper()
	original := make([]btc.DepositAddressView, len(n.nodes))
	for i, node := range n.nodes {
		var q btc.QueryDepositAddressResponse
		queryD15Proto(t, n, n.nodes[0], 0, &q, "deposit-address", node.owner)
		if q.Address.ScanStartBlock.Height != 2 || q.Address.Status != "Registered" {
			t.Fatal(q.Address)
		}
		original[i] = q.Address
	}
	old := string(n.coreCall("getblockhash", "2"))
	n.coreCall("invalidateblock", old)
	n.coreCall("generatetoaddress", "10", miner)
	e := exportD15ScanEvidence(t, n, n.nodes[0], chainhash.Hash{}, nil, 12)
	submitD19ActivationBranch(t, n, e, 2, 11)
	for i, node := range n.nodes {
		var q btc.QueryDepositAddressResponse
		queryD15Proto(t, n, n.nodes[0], 0, &q, "deposit-address", node.owner)
		if q.Address.Status != "Registered" || q.Address.RegistrationId != original[i].RegistrationId || !bytes.Equal(q.Address.Script, original[i].Script) || !bytes.Equal(q.Address.ScanStartBlock.Hash, original[i].ScanStartBlock.Hash) {
			t.Fatal("scan-start fork changed binding", q.Address)
		}
		raw, err := json.Marshal(q.Address)
		if err != nil {
			t.Fatal(err)
		}
		n.retain("scan-start-orphaned-"+node.owner+".json.txt", raw)
	}
	t.Log("D19_T02A_SCAN_START_REORG_PASS original_height=2 common_ancestor=1 addresses=3")
}

// The existing SPV store deliberately discards non-winning branch fragments.
// Keep the complete winning fork in one existing <=128-header message.
func submitD19ActivationBranch(t *testing.T, n *validatorNetwork, e D15ScanEvidence, from, to uint32) int64 {
	t.Helper()
	if to < from || to-from+1 > 128 {
		t.Fatal("activation fixture exceeds admitted header batch")
	}
	rawByHash := make(map[chainhash.Hash][]byte)
	for _, raw := range e.Headers {
		var h wire.BlockHeader
		if err := h.Deserialize(bytes.NewReader(raw)); err != nil {
			t.Fatal(err)
		}
		rawByHash[h.BlockHash()] = raw
	}
	args := []string{"submit-headers"}
	for height := from; height <= to; height++ {
		hash, err := chainhash.NewHashFromStr(string(n.coreCall("getblockhash", fmt.Sprint(height))))
		if err != nil {
			t.Fatal(err)
		}
		raw, ok := rawByHash[*hash]
		if !ok {
			t.Fatal("P2P publication omitted complete activation branch", height, hash)
		}
		args = append(args, hex.EncodeToString(raw))
	}
	result := submitD15(t, n, n.nodes[2], args...)
	requireD15Success(t, result)
	for _, node := range n.nodes {
		waitD15Progress(t, node, e.Next, func(p liveProgress) bool {
			return p.RegistryHeight >= uint64(result.Height) && p.Phase == "waiting_transport" && p.Hash == string(n.coreCall("getbestblockhash"))
		})
	}
	return result.Height
}
