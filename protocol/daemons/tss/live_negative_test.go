package tss

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/cosmos/gogoproto/jsonpb"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (n *liveNetwork) waitGovernanceStatus(t *testing.T, id int, want string) {
	t.Helper()
	client := http.Client{Timeout: 3 * time.Second}
	deadline := time.Now().Add(65 * time.Second)
	for time.Now().Before(deadline) {
		response, e := client.Get(fmt.Sprintf("http://127.0.0.1:%s/cosmos/gov/v1/proposals/%d", n.nodes[0].api, id))
		if e == nil {
			var v struct {
				Proposal struct {
					Status string `json:"status"`
				} `json:"proposal"`
			}
			e = json.NewDecoder(response.Body).Decode(&v)
			response.Body.Close()
			if e == nil && v.Proposal.Status == want {
				t.Logf("GOVERNANCE_STATUS proposal=%d status=%s", id, want)
				return
			}
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatal("governance did not reach expected status", id, want)
}

func TestLiveTSSGovernanceRejections(t *testing.T) {
	n := newLiveNetworkWithDeposit(t, 3, 3, "2")
	committee := types.TSSCommittee{Version: 1, WalletId: n.wallet, BitcoinGenesis: chaincfg.RegressionNetParams.GenesisHash[:], Algorithm: "secp256k1-schnorr", RequiredSigners: 2, Status: "Uninitialized"}
	for _, v := range n.committee() {
		committee.Members = append(committee.Members, v.member)
	}
	proposal := func(id int, deposit string) {
		path := filepath.Join(n.work, fmt.Sprintf("rejected-proposal-%d.json", id))
		liveJSON(t, path, map[string]any{"messages": []json.RawMessage{govJSON(t, &types.MsgProposeTSSConfig{Authority: n.authority(t), Committee: &committee})}, "metadata": "", "deposit": deposit, "title": "Isolated admission rejection", "summary": "Must not execute an unapproved candidate", "expedited": false})
		t.Log("PROPOSAL_TX", n.broadcast(n.nodes[0], "tx", "gov", "submit-proposal", path))
	}
	proposal(1, "1adv4tnt")
	n.waitGovernanceStatus(t, 1, "PROPOSAL_STATUS_DEPOSIT_PERIOD")
	proposal(2, "2adv4tnt")
	n.waitGovernanceStatus(t, 2, "PROPOSAL_STATUS_REJECTED")
	// An ordinary account signs its own authority field. This does not use or
	// impersonate a governance module private key; the keeper must reject it.
	unsigned := filepath.Join(n.work, "ordinary-candidate-unsigned.json")
	signed := filepath.Join(n.work, "ordinary-candidate-signed.json")
	liveJSON(t, unsigned, map[string]any{"body": map[string]any{"messages": []json.RawMessage{govJSON(t, &types.MsgProposeTSSConfig{Authority: n.nodes[0].account, Committee: &committee})}, "memo": "", "timeout_height": "0", "extension_options": []any{}, "non_critical_extension_options": []any{}}, "auth_info": map[string]any{"signer_infos": []any{}, "fee": map[string]any{"amount": []any{map[string]string{"denom": "adv4tnt", "amount": "250000000000000000"}}, "gas_limit": "10000000", "payer": "", "granter": ""}}, "signatures": []any{}})
	n.cli("tx", "sign", unsigned, "--from", "validator", "--keyring-backend", "test", "--home", n.nodes[0].home, "--chain-id", n.chain, "--node", "tcp://127.0.0.1:"+n.nodes[0].rpc, "--output-document", signed)
	raw := n.cli("tx", "broadcast", signed, "--node", "tcp://127.0.0.1:"+n.nodes[0].rpc, "--broadcast-mode", "sync", "--output", "json")
	var tx struct {
		Code uint32 `json:"code"`
		Hash string `json:"txhash"`
	}
	if e := json.Unmarshal(raw, &tx); e != nil || tx.Code != 0 || tx.Hash == "" {
		t.Fatal("signed rejection transaction not admitted", e, string(raw))
	}
	rejected := false
	client := http.Client{Timeout: 2 * time.Second}
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		response, e := client.Get("http://127.0.0.1:" + n.nodes[0].rpc + "/tx?hash=0x" + tx.Hash)
		if e == nil {
			var v struct {
				Result *struct {
					Outcome struct {
						Code uint32 `json:"code"`
						Log  string `json:"log"`
					} `json:"tx_result"`
				} `json:"result"`
			}
			e = json.NewDecoder(response.Body).Decode(&v)
			response.Body.Close()
			if e == nil && v.Result != nil {
				if v.Result.Outcome.Code == 0 {
					t.Fatal("ordinary account recorded candidate")
				}
				t.Logf("ORDINARY_AUTHORITY_REJECTED tx=%s code=%d", tx.Hash, v.Result.Outcome.Code)
				rejected = true
				break
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !rejected {
		t.Fatal("rejection transaction did not commit")
	}
	for _, node := range n.committee() {
		reader, e := NewStateClient("http://127.0.0.1:" + node.api)
		if e != nil {
			t.Fatal(e)
		}
		state, e := reader.State(context.Background(), 0, nil, 0)
		reader.Close()
		if e != nil || state.LastSequence != 0 || state.Current != nil || state.Pending != nil {
			t.Fatal("rejected authorization changed public TSS state", e)
		}
		walletRaw := n.cli("query", "btcbridge", "tss-state", "--wallet-id", hex.EncodeToString(n.wallet), "--node", "tcp://127.0.0.1:"+node.rpc, "--output", "json")
		var walletState types.QueryTSSStateResponse
		if e = (&jsonpb.Unmarshaler{}).Unmarshal(strings.NewReader(string(walletRaw)), &walletState); e != nil || walletState.Current != nil || walletState.Pending != nil {
			t.Fatal("unapproved wallet configuration persisted", e)
		}
		if _, e = os.Stat(filepath.Join(node.tssHome, "journal.db")); !os.IsNotExist(e) {
			t.Fatal("unapproved SDK session was started", e)
		}
		files, e := filepath.Glob(filepath.Join(node.tssHome, "prepared-*.public"))
		if e != nil || len(files) != 0 {
			t.Fatal("unapproved candidate prepared", e)
		}
	}
	t.Log("AUTHORIZATION_REJECTIONS_PASS no_task_no_candidate_no_sdk")
}
