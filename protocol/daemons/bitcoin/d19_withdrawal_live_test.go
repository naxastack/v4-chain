package bitcoin_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLiveD19WithdrawalPlanning(t *testing.T) {
	if os.Getenv("NAXA_D19_WITHDRAWAL_LIVE") != "1" {
		t.Skip("explicit isolated withdrawal admission required")
	}
	t.Setenv("NAXA_D19_DERIVED_LIVE", "1")
	TestLiveD19DerivedAddressRegistration(t)
}
func runD19WithdrawalPlanning(t *testing.T, n *validatorNetwork, txid chainhash.Hash, miner string, paymentHeight uint32) {
	t.Helper()
	destination := string(n.coreCall("getnewaddress", "withdrawal-destination", "bech32m"))
	owner := n.nodes[0]
	client := strings.Repeat("11", 16)
	query := func(out interface {
		ProtoMessage()
		Reset()
		String() string
	}, args ...string) {
		queryD15Proto(t, n, n.nodes[0], 0, out, args...)
	}
	fail := func(r D15CommandResult) {
		if r.Code == 0 {
			t.Fatalf("negative command succeeded: %+v", r)
		}
	}
	request := func(key string) []byte {
		r := submitD15(t, n, owner, "request-withdrawal", destination, "3000", "2000", "1000", "--client-id", key)
		requireD15Success(t, r)
		var list btc.QueryWithdrawalsResponse
		query(&list, "withdrawals", "--owner", owner.owner)
		for _, v := range list.Requests {
			var contract struct{ ClientID [16]byte }
			if json.Unmarshal(v.ContractJson, &contract) != nil {
				t.Fatal("request contract")
			}
			if hex.EncodeToString(contract.ClientID[:]) == key {
				return v.RequestId
			}
		}
		t.Fatal("request not found")
		return nil
	}
	id := request(client)
	t.Log("D19_T03_REQUEST_LOCKED")
	rid := hex.EncodeToString(id)
	requireD15Success(t, submitD15(t, n, owner, "request-withdrawal", destination, "3000", "2000", "1000", "--client-id", client))
	var totals btc.QueryWithdrawalParamsResponse
	query(&totals, "withdrawal-params")
	if totals.OpenRequests != 1 || totals.LockedSat != 3000 {
		t.Fatal("duplicate debit", totals)
	}
	fail(submitD15(t, n, owner, "request-withdrawal", destination, "3001", "2000", "1000", "--client-id", client))
	inputs := filepath.Join(n.work, "withdrawal-inputs.json")
	fixtureJSON(t, inputs, []map[string]any{{"txid": txid.String(), "vout": 1}})
	fail(submitD15(t, n, n.nodes[2], "propose-withdrawal-plan", rid, inputs, "--fee-rate-sat-vb", "100"))
	planned := submitD15(t, n, n.nodes[2], "propose-withdrawal-plan", rid, inputs, "--fee-rate-sat-vb", "1")
	requireD15Success(t, planned)
	requireD15Success(t, submitD15(t, n, n.nodes[2], "propose-withdrawal-plan", rid, inputs, "--fee-rate-sat-vb", "1"))
	var plan btc.QueryWithdrawalPlanResponse
	query(&plan, "withdrawal-plan", rid, "1")
	if plan.Plan.ChangeSat != 2000 || plan.Plan.ReceiveSat+plan.Plan.FeeSat != 3000 || plan.Plan.ValidationStatus != "ReadyForRevalidation" {
		t.Fatal("invalid plan", plan)
	}
	var held btc.QueryWithdrawalInputResponse
	query(&held, "withdrawal-input", txid.String(), "1")
	if !held.Reserved || !bytes.Equal(held.RequestId, id) {
		t.Fatal("input not held", held)
	}
	t.Log("D19_T03_PLAN_RESERVED_CROSS_OWNER")
	second := request(strings.Repeat("22", 16))
	fail(submitD15(t, n, n.nodes[2], "propose-withdrawal-plan", hex.EncodeToString(second), inputs, "--fee-rate-sat-vb", "1"))
	fail(submitD15(t, n, n.nodes[1], "cancel-withdrawal", rid))
	// Real Bitcoin fork while funds and the original input remain locked.
	before := queryD15Snapshot(t, n, n.height(n.nodes[0])-1, txid, []uint32{0, 1, 2})
	runD19DerivedCreditedReorg(t, n, txid, before, miner, paymentHeight)
	query(&plan, "withdrawal-plan", rid, "1")
	if !strings.HasPrefix(plan.Plan.ValidationStatus, "Blocked:") {
		t.Fatal("stale plan survived reinclusion", plan)
	}
	query(&held, "withdrawal-input", txid.String(), "1")
	if !held.Reserved {
		t.Fatal("fork released locked input")
	}
	requireD15Success(t, submitD15(t, n, owner, "revoke-withdrawal-plan", rid))
	replan := submitD15(t, n, n.nodes[2], "propose-withdrawal-plan", rid, inputs, "--fee-rate-sat-vb", "2")
	requireD15Success(t, replan)
	t.Log("D19_T03_REORG_REPLANNED")
	query(&plan, "withdrawal-plan", rid, "2")
	if plan.Plan.ValidationStatus != "ReadyForRevalidation" {
		t.Fatal("canonical replan", plan)
	}
	// Every actual validator must query the same committed contract and reservation.
	for _, node := range n.nodes {
		eventually(t, 30*time.Second, func() bool { return n.height(node) > replan.Height })
		var other btc.QueryWithdrawalPlanResponse
		queryD15Proto(t, n, node, replan.Height, &other, "withdrawal-plan", rid, "2")
		if !bytes.Equal(plan.Plan.PlanId, other.Plan.PlanId) || !bytes.Equal(plan.Plan.UnsignedTx, other.Plan.UnsignedTx) {
			t.Fatal("validator plan disagreement")
		}
	}
	t.Log("D19_T03_VALIDATORS_AGREE")
	// Expiry blocks authorization but does not release coins or reservations.
	expiry := plan.Plan.ExpiryHeight
	eventually(t, 3*time.Minute, func() bool { return uint64(n.height(n.nodes[0])) > expiry+1 })
	query(&plan, "withdrawal-plan", rid, "2")
	if !strings.HasPrefix(plan.Plan.ValidationStatus, "Blocked:") {
		t.Fatal("expired plan ready")
	}
	query(&totals, "withdrawal-params")
	if totals.LockedSat != 6000 {
		t.Fatal("expiry refunded", totals)
	}
	requireD15Success(t, submitD15(t, n, owner, "cancel-withdrawal", rid))
	requireD15Success(t, submitD15(t, n, owner, "cancel-withdrawal", rid))
	requireD15Success(t, submitD15(t, n, owner, "cancel-withdrawal", hex.EncodeToString(second)))
	query(&held, "withdrawal-input", txid.String(), "1")
	query(&totals, "withdrawal-params")
	if held.Reserved || totals.OpenRequests != 0 || totals.LockedSat != 0 {
		t.Fatal("cancel leaked locks", held, totals)
	}

	// Exercise real governance closure while another request remains locked.
	third := request(strings.Repeat("33", 16))
	govPrefix := strings.SplitN(owner.owner, "1", 2)[0]
	authority, err := bech32.ConvertAndEncode(govPrefix, authtypes.NewModuleAddress("gov"))
	if err != nil {
		t.Fatal(err)
	}
	rawProposals := cli(t, n.bin, "query", "gov", "proposals", "--node", "tcp://127.0.0.1:"+owner.rpc, "--output", "json")
	var proposals struct {
		Proposals []struct {
			ID string `json:"id"`
		}
	}
	if err = json.Unmarshal(rawProposals, &proposals); err != nil {
		t.Fatal(err)
	}
	var largest uint64
	for _, proposal := range proposals.Proposals {
		v, e := strconv.ParseUint(proposal.ID, 10, 64)
		if e != nil {
			t.Fatal(e)
		}
		if v > largest {
			largest = v
		}
	}
	wp := btc.DefaultWithdrawalParams()
	wp.Version = 2
	wp.Enabled = false
	payload := map[string]any{"messages": []json.RawMessage{d19GovernanceMessage(t, &btc.MsgConfigureWithdrawalParams{Authority: authority, Params: wp})}, "metadata": "", "deposit": "1adv4tnt", "title": "Disable isolated withdrawal requests", "summary": "Keep existing unapproved refunds available", "expedited": false}
	proposalFile := filepath.Join(n.work, "withdrawal-disable-proposal.json")
	fixtureJSON(t, proposalFile, payload)
	rawPayload, _ := json.Marshal(payload)
	n.retain("withdrawal-disable-proposal.json.txt", rawPayload)
	broadcastGov := func(node *voteNode, args ...string) {
		hash := n.broadcast(n.nodes[0], node, args)
		eventually(t, 40*time.Second, func() bool { _, ok := n.committed(n.nodes[0], hash); return ok })
		t.Log("D19_T03_GOV", hash)
	}
	broadcastGov(owner, "tx", "gov", "submit-proposal", proposalFile)
	for _, node := range n.nodes {
		broadcastGov(node, "tx", "gov", "vote", strconv.FormatUint(largest+1, 10), "yes")
	}
	eventually(t, 60*time.Second, func() bool {
		query(&totals, "withdrawal-params")
		return totals.Params.Version == 2 && !totals.Params.Enabled
	})
	if totals.LockedSat != 3000 {
		t.Fatal("disable refunded without owner", totals)
	}
	fail(submitD15(t, n, owner, "request-withdrawal", destination, "3000", "2000", "1000", "--client-id", strings.Repeat("44", 16)))
	requireD15Success(t, submitD15(t, n, owner, "cancel-withdrawal", hex.EncodeToString(third)))
	query(&totals, "withdrawal-params")
	if totals.LockedSat != 0 || totals.OpenRequests != 0 {
		t.Fatal("disabled refund failed", totals)
	}
	rawTotals, _ := json.Marshal(totals)
	n.retain("withdrawal-disabled-final.json.txt", rawTotals)
	t.Log("D19_T03_GOV_DISABLED_REFUND_PASS")
	final := queryD15Snapshot(t, n, n.height(n.nodes[0])-1, txid, []uint32{0, 1, 2})
	if final.Supply != 17000 || final.Balances[owner.owner] != 10000 || final.Balances[n.nodes[1].owner] != 5000 {
		t.Fatal("lock/cancel changed supply", final)
	}
	prefix := strings.SplitN(owner.owner, "1", 2)[0]
	escrow, e := bech32.ConvertAndEncode(prefix, authtypes.NewModuleAddress("btcbridge"))
	if e != nil {
		t.Fatal(e)
	}
	raw := cli(t, n.bin, "query", "bank", "balances", escrow, "--node", "tcp://127.0.0.1:"+owner.rpc, "--output", "json")
	n.retain("withdrawal-escrow-final.json.txt", raw)
	var bank struct {
		Balances []struct{ Denom, Amount string }
	}
	if e = json.Unmarshal(raw, &bank); e != nil {
		t.Fatal(e)
	}
	for _, coin := range bank.Balances {
		if coin.Denom == "naxabtc" && coin.Amount != "0" {
			t.Fatal("escrow not refunded")
		}
	}
	// Keep a final immutable contract sample and the actual queried balances.
	raw, _ = json.Marshal(plan)
	n.retain("withdrawal-plan-final.json.txt", raw)
	raw, _ = json.Marshal(final)
	n.retain("withdrawal-bank-final.json.txt", raw)
	t.Log("D19_T03_PASS real_governance=true actual_cli=true validators=3 cross_owner_input=true double_reservation_rejected=true expiry_keeps_locked=true canonical_replan=true supply=17000 signing_and_broadcast=false final_height=" + strconv.FormatInt(final.Height, 10))
}
