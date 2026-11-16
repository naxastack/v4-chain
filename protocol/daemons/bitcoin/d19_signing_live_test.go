package bitcoin_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	"github.com/cosmos/gogoproto/jsonpb"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	tssnode "github.com/dydxprotocol/v4-chain/protocol/daemons/tss"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLiveD19WithdrawalSigning(t *testing.T) {
	if os.Getenv("NAXA_D19_WITHDRAWAL_SIGNING_LIVE") != "1" {
		t.Skip("explicit isolated withdrawal signing admission required")
	}
	t.Setenv("NAXA_D19_DERIVED_LIVE", "1")
	TestLiveD19DerivedAddressRegistration(t)
}
func runD19WithdrawalSigning(t *testing.T, n *validatorNetwork, deposit chainhash.Hash) {
	owner := n.nodes[0]
	destination := string(n.coreCall("getnewaddress", "withdrawal-signing-destination", "bech32m"))
	requireD15Success(t, submitD15(t, n, owner, "request-withdrawal", destination, "3000", "2000", "1000", "--client-id", "77777777777777777777777777777777"))
	var list btc.QueryWithdrawalsResponse
	queryD15Proto(t, n, owner, 0, &list, "withdrawals", "--owner", owner.owner)
	if len(list.Requests) != 1 {
		t.Fatal("one locked request required", list)
	}
	id := list.Requests[0].RequestId
	rid := hex.EncodeToString(id)
	inputs := filepath.Join(n.work, "signing-inputs.json")
	fixtureJSON(t, inputs, []map[string]any{{"txid": deposit.String(), "vout": 0}, {"txid": deposit.String(), "vout": 1}})
	requireD15Success(t, submitD15(t, n, owner, "propose-withdrawal-plan", rid, inputs, "--fee-rate-sat-vb", "1"))
	var plan btc.QueryWithdrawalPlanResponse
	queryD15Proto(t, n, owner, 0, &plan, "withdrawal-plan", rid, "1")
	requireD15Success(t, submitD15(t, n, n.nodes[2], "authorize-withdrawal", rid, hex.EncodeToString(plan.Plan.PlanId)))
	var permitView btc.QueryWithdrawalPermitResponse
	queryD15Proto(t, n, owner, 0, &permitView, "withdrawal-permit", rid)
	var permit redemption.SignPermit
	if json.Unmarshal(permitView.PermitJson, &permit) != nil {
		t.Fatal("permit JSON")
	}
	pid := hex.EncodeToString(permit.ID[:])
	if r := submitD15(t, n, owner, "cancel-withdrawal", rid); r.Code == 0 {
		t.Fatal("authorized refund succeeded")
	}
	var publicPlan redemption.Plan
	if json.Unmarshal(plan.Plan.ContractJson, &publicPlan) != nil {
		t.Fatal("plan decode")
	}
	runD19SigningMaintenanceFence(t, n, publicPlan.Inputs, permit, 3, true)
	attemptNumber := 1
	if os.Getenv("NAXA_D19_SIGNING_FAULTS") == "1" {
		attemptNumber = runD19SigningUncertainRecovery(t, n, permit)
	} else {
		requireD15Success(t, submitD15(t, n, n.nodes[2], "start-withdrawal-sign-attempt", pid, "1,2"))
	}
	var signed []byte
	if os.Getenv("NAXA_D19_WITHDRAWAL_SETTLEMENT_LIVE") == "1" {
		var request redemption.Request
		if json.Unmarshal(list.Requests[0].ContractJson, &request) != nil {
			t.Fatal("request contract")
		}
		signed = awaitD19SettlementSignature(t, n, permit, redemption.SigningContract{Version: 2, Request: request, Plan: publicPlan})
	} else {
		eventually(t, 100*time.Second, func() bool {
			for _, node := range n.nodes[:2] {
				raw, e := os.ReadFile(tssnode.SigningResultPath(filepath.Join(node.home, "tss"), permit.ID))
				if e != nil {
					return false
				}
				if signed == nil {
					signed = raw
				} else if !bytes.Equal(signed, raw) {
					t.Fatal("signers produced different complete transaction")
				}
			}
			return len(signed) > 0
		})
	}
	var request redemption.Request
	var p redemption.Plan
	if json.Unmarshal(list.Requests[0].ContractJson, &request) != nil || json.Unmarshal(plan.Plan.ContractJson, &p) != nil {
		t.Fatal("complete contract")
	}
	if len(p.Inputs) != 2 || bytes.Equal(p.Inputs[0].Script, p.Inputs[1].Script) {
		t.Fatal("two distinct derived input addresses required")
	}
	result, e := redemption.VerifySignedTransaction(redemption.SigningContract{Version: 2, Request: request, Plan: p}, signed)
	if e != nil {
		t.Fatal(e)
	}
	var decoded struct {
		TxID string            `json:"txid"`
		Vin  []json.RawMessage `json:"vin"`
		Vout []json.RawMessage `json:"vout"`
	}
	decodedRaw := n.coreCall("decoderawtransaction", hex.EncodeToString(signed))
	n.retain("signing-core-decoderawtransaction.json.txt", decodedRaw)
	if json.Unmarshal(decodedRaw, &decoded) != nil || decoded.TxID != result.TxID.String() || len(decoded.Vin) != len(p.Inputs) || len(decoded.Vout) < 1 || len(decoded.Vout) > 2 {
		t.Fatal("Bitcoin decoded a different signed contract", string(decodedRaw))
	}
	var accepted []struct {
		Allowed      bool
		RejectReason string `json:"reject-reason"`
	}
	raw := n.coreCall("testmempoolaccept", `["`+hex.EncodeToString(signed)+`"]`)
	n.retain("signing-core-testmempoolaccept.json.txt", raw)
	if json.Unmarshal(raw, &accepted) != nil || len(accepted) != 1 || !accepted[0].Allowed {
		t.Fatal("Bitcoin rejected signed contract", string(raw))
	}
	signedPath := filepath.Join(n.work, "withdrawal-signed.tx")
	if e = os.WriteFile(signedPath, signed, 0600); e != nil {
		t.Fatal(e)
	}
	requireD15Success(t, submitD15(t, n, n.nodes[2], "submit-withdrawal-signature", pid, signedPath))
	requireD15Success(t, submitD15(t, n, n.nodes[2], "submit-withdrawal-signature", pid, signedPath))
	for _, node := range n.nodes {
		var out btc.QueryWithdrawalSignedResponse
		queryD15Proto(t, n, node, 0, &out, "withdrawal-signed", pid)
		var view redemption.SignedWithdrawal
		if json.Unmarshal(out.SignedJson, &view) != nil || view.TxID != result.TxID || !bytes.Equal(view.SignedTx, signed) {
			t.Fatal("chain result mismatch")
		}
		n.retain("signing-result-"+node.rpc+".json.txt", out.SignedJson)
	}
	var totals btc.QueryWithdrawalParamsResponse
	queryD15Proto(t, n, owner, 0, &totals, "withdrawal-params")
	if totals.LockedSat != 3000 || totals.OpenRequests != 1 {
		t.Fatal("signature prematurely settled liability", totals)
	}
	bankState := queryD15Snapshot(t, n, n.height(n.nodes[0])-1, deposit, []uint32{0, 1, 2})
	if bankState.Supply != 17000 || bankState.Balances[owner.owner] != 7000 || bankState.Balances[n.nodes[1].owner] != 5000 || bankState.Balances[n.nodes[2].owner] != 2000 {
		t.Fatal("signing changed bank supply or balances", bankState)
	}
	moduleAddress, e := bech32.ConvertAndEncode(strings.SplitN(owner.owner, "1", 2)[0], authtypes.NewModuleAddress(btc.ModuleName))
	if e != nil {
		t.Fatal(e)
	}
	var moduleBalance struct{ Balance struct{ Amount string } }
	if e = json.Unmarshal(cli(t, n.bin, "query", "bank", "balance", moduleAddress, "naxabtc", "--node", "tcp://127.0.0.1:"+owner.rpc, "--output", "json"), &moduleBalance); e != nil || moduleBalance.Balance.Amount != "3000" {
		t.Fatal("escrow bank balance", moduleBalance, e)
	}
	bankRaw, _ := json.Marshal(bankState)
	n.retain("signing-bank-after.json.txt", bankRaw)
	if os.Getenv("NAXA_D19_WITHDRAWAL_SETTLEMENT_LIVE") == "1" {
		runD19WithdrawalSettlement(t, n, deposit, request, p, permit, signed)
		return
	}
	for _, vout := range []string{"0", "1"} {
		if bytes.Equal(bytes.TrimSpace(n.coreCall("gettxout", deposit.String(), vout)), []byte("null")) {
			t.Fatal("fixture broadcast or spent payment input")
		}
	}
	mempool := bytes.TrimSpace(n.coreCall("getrawmempool"))
	if !emptyD19SigningMempool(mempool) {
		t.Fatal("unexpected broadcast", string(mempool))
	}
	for _, node := range n.nodes[:2] {
		for i := 0; i < 2; i++ {
			path := filepath.Join(node.home, "tss", fmt.Sprintf("withdrawal-%x-attempt-%d-input-%02d-resources.public", permit.ID, attemptNumber, i))
			resources, e := os.ReadFile(path)
			if e != nil {
				t.Fatal("missing completed signing resource evidence", e)
			}
			var metrics struct {
				OwnedTasksAfter int
				CloseMillis     int64
			}
			if json.Unmarshal(resources, &metrics) != nil || metrics.OwnedTasksAfter != 0 || metrics.CloseMillis > 5000 {
				t.Fatal("signer resources not closed")
			}
			n.retain(fmt.Sprintf("signing-resources-node-%s-input-%d.json.txt", node.rpc, i), resources)
		}
	}
	runD19SigningMaintenanceFence(t, n, publicPlan.Inputs, permit, 4, false)
	n.stop(owner)
	n.start(owner, true)
	eventually(t, 40*time.Second, func() bool { return n.height(owner) > 0 })
	time.Sleep(3 * time.Second)
	after, e := os.ReadFile(tssnode.SigningResultPath(filepath.Join(owner.home, "tss"), permit.ID))
	if e != nil || !bytes.Equal(after, signed) {
		t.Fatal("restart lost public result", e)
	}
	n.retain("signing-signed-transaction.hex.txt", []byte(hex.EncodeToString(signed)))
	t.Logf("D19_T04_SIGNING_PASS real_three_validators=true threshold=2/3 inputs=2 distinct_hd_paths=true txid=%s core_accepted=true broadcast=false locked_sat=3000 restart=true", result.TxID)
}

func emptyD19SigningMempool(raw []byte) bool {
	var items []string
	return json.Unmarshal(raw, &items) == nil && items != nil && len(items) == 0
}
func TestD19SigningEmptyMempoolFormatting(t *testing.T) {
	for _, raw := range []string{"[]", "[\n]", "[  ]"} {
		if !emptyD19SigningMempool([]byte(raw)) {
			t.Fatal("empty JSON mempool misclassified", raw)
		}
	}
	for _, raw := range []string{"null", "{}", "[\"txid\"]", "[] trailing"} {
		if emptyD19SigningMempool([]byte(raw)) {
			t.Fatal("invalid or nonempty mempool accepted", raw)
		}
	}
}

func runD19SigningMaintenanceFence(t *testing.T, n *validatorNetwork, inputs []redemption.UTXO, permit redemption.SignPermit, proposalID int, blocked bool) {
	t.Helper()
	var state btc.QueryTSSStateResponse
	wallet := hex.EncodeToString(inputs[0].WalletID[:])
	queryD15Proto(t, n, n.nodes[0], 0, &state, "tss-state", "--wallet-id", wallet)
	if state.Current == nil || state.Pending != nil {
		t.Fatal("expected idle active committee")
	}
	candidate := *state.Current
	candidate.Version++
	candidate.Epoch++
	candidate.Status = "Candidate"
	prefix := strings.SplitN(n.nodes[0].owner, "1", 2)[0]
	authority, e := bech32.ConvertAndEncode(prefix, authtypes.NewModuleAddress("gov"))
	if e != nil {
		t.Fatal(e)
	}
	msg := &btc.MsgProposeTSSConfig{Authority: authority, ExpectedVersion: state.Current.Version, Committee: &candidate}
	snapshot, _ := json.Marshal(msg)
	n.retain(fmt.Sprintf("signing-maintenance-input-%d.json.txt", proposalID), snapshot)
	if e := msg.ValidateBasic(); e != nil {
		t.Fatalf("candidate invalid before encoding: %v current=%s candidate=%s", e, state.Current.String(), candidate.String())
	}
	proposal := map[string]any{"messages": []json.RawMessage{d19GovernanceMessage(t, msg)}, "metadata": "", "deposit": "1adv4tnt", "title": "D19 signing maintenance root fence", "summary": "Test committed unsigned-permit guard", "expedited": false}
	path := filepath.Join(n.work, fmt.Sprintf("signing-maintenance-%d.json", proposalID))
	fixtureJSON(t, path, proposal)
	submit := func(node *voteNode, args ...string) {
		hash := n.broadcast(n.nodes[0], node, args)
		eventually(t, 40*time.Second, func() bool { _, ok := n.committed(n.nodes[0], hash); return ok })
	}
	submit(n.nodes[0], "tx", "gov", "submit-proposal", path)
	for _, node := range n.nodes {
		submit(node, "tx", "gov", "vote", strconv.Itoa(proposalID), "yes")
	}
	eventually(t, 3*time.Minute, func() bool {
		raw := cli(t, n.bin, "query", "gov", "proposal", strconv.Itoa(proposalID), "--node", "tcp://127.0.0.1:"+n.nodes[0].rpc, "--output", "json")
		status, err := d19ProposalStatus(raw)
		if err != nil {
			n.retain(fmt.Sprintf("signing-proposal-status-error-%d.json.txt", proposalID), raw)
			t.Fatal("proposal status JSON", err)
		}
		if status == "PROPOSAL_STATUS_VOTING_PERIOD" || status == "PROPOSAL_STATUS_DEPOSIT_PERIOD" {
			return false
		}
		want := "PROPOSAL_STATUS_PASSED"
		if blocked {
			want = "PROPOSAL_STATUS_FAILED"
		}
		if status != want {
			t.Fatalf("root fence status %s, wanted %s", status, want)
		}
		n.retain(fmt.Sprintf("signing-maintenance-proposal-%d.json.txt", proposalID), raw)
		return true
	})
	queryD15Proto(t, n, n.nodes[0], 0, &state, "tss-state", "--wallet-id", wallet)
	if blocked && state.Pending != nil {
		t.Fatal("unsigned permit did not fence maintenance")
	}
	if !blocked && (state.Pending == nil || state.Pending.Epoch != candidate.Epoch) {
		t.Fatal("Signed did not release maintenance guard")
	}
	t.Logf("D19_T04_MAINTENANCE_FENCE permit=%x blocked=%t proposal=%d", permit.ID, blocked, proposalID)
}

// Keep all consensus validators online while suppressing one local signing
// component. The failed task must not be resumed after a process restart.
func runD19SigningUncertainRecovery(t *testing.T, n *validatorNetwork, p redemption.SignPermit, owners ...*voteNode) int {
	t.Helper()
	owner := n.nodes[0]
	if len(owners) == 1 {
		owner = owners[0]
	}
	pid := hex.EncodeToString(p.ID[:])
	offlineSigner := n.nodes[2]
	n.stop(offlineSigner)
	filtered := []string{}
	for _, arg := range offlineSigner.args {
		if !strings.HasPrefix(arg, "--tss-withdrawal-signing-enabled=") {
			filtered = append(filtered, arg)
		}
	}
	offlineSigner.args = append(filtered, "--tss-withdrawal-signing-enabled=false")
	n.start(offlineSigner, true)
	eventually(t, time.Minute, func() bool { return n.height(offlineSigner) > 0 })
	requireD15Success(t, submitD15(t, n, n.nodes[1], "start-withdrawal-sign-attempt", pid, "1,3"))
	var first btc.QueryWithdrawalSignAttemptResponse
	queryD15Proto(t, n, n.nodes[0], 0, &first, "withdrawal-sign-attempt", pid)
	var old redemption.SignAttempt
	if json.Unmarshal(first.AttemptJson, &old) != nil || old.Number != 1 {
		t.Fatal("first attempt")
	}
	var failure []byte
	eventually(t, 90*time.Second, func() bool {
		paths, _ := filepath.Glob(filepath.Join(n.nodes[0].home, "tss", "failure-*.public"))
		for _, path := range paths {
			raw, e := os.ReadFile(path)
			if e != nil {
				continue
			}
			var record struct{ Stage string }
			if json.Unmarshal(raw, &record) == nil && record.Stage == "withdrawal-signing" {
				failure = raw
				return true
			}
		}
		return false
	})
	n.retain("signing-zero-peer-failure.json.txt", failure)
	if _, e := os.Stat(tssnode.SigningResultPath(filepath.Join(n.nodes[0].home, "tss"), p.ID)); !os.IsNotExist(e) {
		t.Fatal("missing signer nevertheless produced full transaction", e)
	}
	n.stop(n.nodes[0])
	n.start(n.nodes[0], true)
	eventually(t, 3*time.Minute, func() bool { return uint64(n.height(n.nodes[0])) >= old.NotAfterHeight })
	if r := submitD15(t, n, owner, "cancel-withdrawal", hex.EncodeToString(p.RequestID[:])); r.Code == 0 {
		t.Fatal("failed session refunded authorized obligation")
	}
	if os.Getenv(t07Joint) == "1" {
		if !emptyD19SigningMempool(n.coreCall("getrawmempool")) {
			t.Fatal("failed signing attempt broadcast a payment")
		}
		t07Checkpoint(t, n, "sign-failed", 0, 17000, 3000)
	}
	requireD15Success(t, submitD15(t, n, n.nodes[1], "start-withdrawal-sign-attempt", pid, "1,2"))
	var second btc.QueryWithdrawalSignAttemptResponse
	queryD15Proto(t, n, n.nodes[0], 0, &second, "withdrawal-sign-attempt", pid)
	var fresh redemption.SignAttempt
	if json.Unmarshal(second.AttemptJson, &fresh) != nil || fresh.Number != 2 || fresh.SessionIDs[0] == old.SessionIDs[0] {
		t.Fatal("restart reused old SDK session")
	}
	n.retain("signing-first-attempt.json.txt", first.AttemptJson)
	n.retain("signing-recovered-attempt.json.txt", second.AttemptJson)
	t.Log("D19_T04_UNCERTAIN_RECOVERY_PASS zero_peer=true node_restart=true old_session_not_resumed=true refund=false fresh_attempt=2")
	return 2
}

func TestD19SigningMaintenanceMessageRoundTrip(t *testing.T) {
	var members []btc.TSSMember
	for i := 0; i < 3; i++ {
		members = append(members, btc.TSSMember{NodeId: fmt.Sprint("node", i), Slot: uint32(i + 1), PeerId: fmt.Sprint("peer", i), IdentityPublic: bytes.Repeat([]byte{byte(i + 1)}, 32), DkgAuthPublic: bytes.Repeat([]byte{byte(i + 1)}, 33), Addresses: []string{fmt.Sprintf("/ip4/127.0.0.1/tcp/%d", 12000+i)}})
	}
	current := &btc.TSSCommittee{Version: 1, WalletId: bytes.Repeat([]byte{0x42}, 32), BitcoinGenesis: chaincfg.RegressionNetParams.GenesisHash[:], Algorithm: "secp256k1-schnorr", Members: members, RequiredSigners: 2, Epoch: 1, RootId: bytes.Repeat([]byte{3}, 32), Status: "Active"}
	raw, e := (&jsonpb.Marshaler{OrigName: true}).MarshalToString(&btc.QueryTSSStateResponse{Height: 10, Current: current})
	if e != nil {
		t.Fatal(e)
	}
	var view btc.QueryTSSStateResponse
	if e = codec.NewProtoCodec(codectypes.NewInterfaceRegistry()).UnmarshalJSON([]byte(raw), &view); e != nil {
		t.Fatal(e)
	}
	candidate := *view.Current
	candidate.Version++
	candidate.Epoch++
	candidate.Status = "Candidate"
	m := &btc.MsgProposeTSSConfig{Authority: sdk.AccAddress(bytes.Repeat([]byte{7}, 20)).String(), ExpectedVersion: view.Current.Version, Committee: &candidate}
	if e = m.ValidateBasic(); e != nil {
		t.Fatal("queried candidate", e, candidate.String())
	}
	registry := codectypes.NewInterfaceRegistry()
	btc.RegisterInterfaces(registry)
	var decoded sdk.Msg
	encoded := d19GovernanceMessage(t, m)
	if e = codec.NewProtoCodec(registry).UnmarshalInterfaceJSON(encoded, &decoded); e != nil {
		t.Fatal("governance decode", e, string(encoded))
	}
	if e = decoded.(*btc.MsgProposeTSSConfig).ValidateBasic(); e != nil {
		t.Fatal("decoded candidate", e, decoded)
	}
}

func TestLiveD19SigningGovernancePreflight(t *testing.T) {
	if os.Getenv("NAXA_D19_SIGNING_PREFLIGHT_ONLY") != "1" {
		t.Skip("explicit isolated governance preflight required")
	}
	t.Setenv("NAXA_D19_DERIVED_LIVE", "1")
	t.Setenv("NAXA_D19_WITHDRAWAL_SIGNING_LIVE", "1")
	TestLiveD19DerivedAddressRegistration(t)
}

func d19ProposalStatus(raw []byte) (string, error) {
	var out struct {
		Proposal struct{ Status json.RawMessage }
	}
	if e := json.Unmarshal(raw, &out); e != nil {
		return "", e
	}
	if len(out.Proposal.Status) == 0 {
		return "", fmt.Errorf("missing proposal status")
	}
	var text string
	if out.Proposal.Status[0] == '"' {
		if e := json.Unmarshal(out.Proposal.Status, &text); e != nil {
			return "", e
		}
		if value, ok := govv1.ProposalStatus_value[text]; ok && value >= 1 && value <= 5 {
			return govv1.ProposalStatus_name[value], nil
		}
	} else {
		text = string(out.Proposal.Status)
	}
	value, e := strconv.ParseInt(text, 10, 32)
	if e != nil || value < 1 || value > 5 {
		return "", fmt.Errorf("unsupported proposal status")
	}
	return govv1.ProposalStatus_name[int32(value)], nil
}
func TestD19SigningProposalStatusEncodings(t *testing.T) {
	for _, raw := range []string{`{"proposal":{"status":3}}`, `{"proposal":{"status":"PROPOSAL_STATUS_PASSED"}}`} {
		s, e := d19ProposalStatus([]byte(raw))
		if e != nil || s != "PROPOSAL_STATUS_PASSED" {
			t.Fatal("valid proposal status rejected", s, e)
		}
	}
	for _, raw := range []string{`{}`, `{"proposal":{"status":0}}`, `{"proposal":{"status":99}}`} {
		if _, e := d19ProposalStatus([]byte(raw)); e == nil {
			t.Fatal("unknown status accepted")
		}
	}
}
func TestLiveD19WithdrawalSettlement(t *testing.T) {
	if os.Getenv("NAXA_D19_WITHDRAWAL_SETTLEMENT_LIVE") != "1" {
		t.Skip("explicit isolated withdrawal settlement admission required")
	}
	t.Setenv("NAXA_D19_DERIVED_LIVE", "1")
	t.Setenv("NAXA_D19_WITHDRAWAL_SIGNING_LIVE", "1")
	TestLiveD19DerivedAddressRegistration(t)
}
