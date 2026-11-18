package bitcoin_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/broadcast"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	assettypes "github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	clobtypes "github.com/dydxprotocol/v4-chain/protocol/x/clob/types"
	satypes "github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
)

const t06Live = "NAXA_D19_T06_TRADE_BROADCAST_LIVE"

func TestLiveD19TradeAndAutoBroadcast(t *testing.T) {
	if os.Getenv(t06Live) != "1" {
		t.Skip("explicit isolated T06 trading and broadcast admission required")
	}
	t.Setenv("NAXA_D19_WITHDRAWAL_SIGNING_LIVE", "1")
	t.Setenv("NAXA_D19_DERIVED_LIVE", "1")
	TestLiveD19DerivedAddressRegistration(t)
}
func configureT06Genesis(t *testing.T, n *validatorNetwork, state map[string]json.RawMessage) {
	t.Helper()
	c := codec.NewProtoCodec(codectypes.NewInterfaceRegistry())
	var clob clobtypes.GenesisState
	if e := c.UnmarshalJSON(state["clob"], &clob); e != nil {
		t.Fatal(e)
	}
	for _, p := range clob.ClobPairs {
		if p.Id == 100 {
			t.Fatal("T06 pair ID already used")
		}
	}
	clob.ClobPairs = append(clob.ClobPairs, clobtypes.ClobPair{Id: 100, Metadata: &clobtypes.ClobPair_SpotClobMetadata{SpotClobMetadata: &clobtypes.SpotClobMetadata{BaseAssetId: 2, QuoteAssetId: 0}}, StepBaseQuantums: 1000, SubticksPerTick: 1, QuantumConversionExponent: 0, Status: clobtypes.ClobPair_STATUS_ACTIVE})
	clob.SpotResourceParams = clobtypes.DefaultSpotResourceParams()
	raw, e := c.MarshalJSON(&clob)
	if e != nil {
		t.Fatal(e)
	}
	state["clob"] = raw
	var bank banktypes.GenesisState
	if e = c.UnmarshalJSON(state["bank"], &bank); e != nil {
		t.Fatal(e)
	}
	quote := sdk.NewInt64Coin(assettypes.AssetUsdc.Denom, 100000000)
	found := false
	for i := range bank.Balances {
		if bank.Balances[i].Address == n.nodes[0].owner {
			bank.Balances[i].Coins = bank.Balances[i].Coins.Add(quote)
			found = true
		}
	}
	if !found {
		t.Fatal("missing seller genesis account")
	}
	bank.Supply = nil
	for _, b := range bank.Balances {
		bank.Supply = bank.Supply.Add(b.Coins...)
	}
	raw, e = c.MarshalJSON(&bank)
	if e != nil {
		t.Fatal(e)
	}
	state["bank"] = raw
}
func t06Query(t *testing.T, n *validatorNetwork, height int64, out proto.Message, args ...string) {
	t.Helper()
	a := append([]string{"query"}, args...)
	a = append(a, "--node", "tcp://127.0.0.1:"+n.nodes[0].rpc, "--output", "json")
	if height > 0 {
		a = append(a, "--height", strconv.FormatInt(height, 10))
	}
	raw := cli(t, n.bin, a...)
	if e := codec.NewProtoCodec(codectypes.NewInterfaceRegistry()).UnmarshalJSON(raw, out); e != nil {
		t.Fatalf("query %v: %v %s", args, e, raw)
	}
}
func t06Send(t *testing.T, n *validatorNetwork, signer *voteNode, args ...string) int64 {
	t.Helper()
	hash := n.broadcast(n.nodes[0], signer, args)
	var height int64
	eventually(t, 40*time.Second, func() bool { var ok bool; height, ok = n.committed(n.nodes[0], hash); return ok })
	return height
}
func t06Position(t *testing.T, n *validatorNetwork, owner string, height int64, number, asset uint32) int64 {
	t.Helper()
	var q satypes.QuerySubaccountResponse
	t06Query(t, n, height, &q, "subaccounts", "show-subaccount", owner, strconv.Itoa(int(number)))
	for _, p := range q.Subaccount.AssetPositions {
		if p.AssetId == asset {
			return p.GetBigQuantums().Int64()
		}
	}
	return 0
}
func t06Balance(t *testing.T, n *validatorNetwork, owner, denom string, height int64) int64 {
	t.Helper()
	var q banktypes.QueryAllBalancesResponse
	t06Query(t, n, height, &q, "bank", "balances", owner)
	return q.Balances.AmountOf(denom).Int64()
}
func t06SetNodeBroadcast(t *testing.T, n *validatorNetwork, node *voteNode, enabled, signing bool) {
	t.Helper()
	height := n.height(node)
	n.stop(node)
	var args []string
	for _, a := range node.args {
		if strings.HasPrefix(a, "--btc-withdrawal-broadcast-enabled=") || strings.HasPrefix(a, "--tss-enabled=") || strings.HasPrefix(a, "--tss-withdrawal-signing-enabled=") {
			continue
		}
		args = append(args, a)
	}
	node.args = append(args, "--btc-withdrawal-broadcast-enabled="+strconv.FormatBool(enabled), "--tss-enabled="+strconv.FormatBool(signing), "--tss-withdrawal-signing-enabled="+strconv.FormatBool(signing))
	n.start(node, true)
	eventually(t, 90*time.Second, func() bool { return n.height(node) > height+1 })
}
func t06DisableNewWithdrawals(t *testing.T, n *validatorNetwork, buyer *voteNode) {
	t.Helper()
	prefix := strings.SplitN(n.nodes[0].owner, "1", 2)[0]
	authority, e := bech32.ConvertAndEncode(prefix, authtypes.NewModuleAddress("gov"))
	if e != nil {
		t.Fatal(e)
	}
	p := btc.DefaultWithdrawalParams()
	p.Version = 2
	p.Enabled = false
	proposal := map[string]any{"messages": []json.RawMessage{d19GovernanceMessage(t, &btc.MsgConfigureWithdrawalParams{Authority: authority, Params: p})}, "metadata": "", "deposit": "1adv4tnt", "title": "T06 stop new requests", "summary": "Historical Signed payment remains payable", "expedited": false}
	path := filepath.Join(n.work, "t06-stop-withdrawals.json")
	fixtureJSON(t, path, proposal)
	t06Send(t, n, n.nodes[0], "tx", "gov", "submit-proposal", path)
	for _, node := range n.nodes {
		t06Send(t, n, node, "tx", "gov", "vote", "3", "yes")
	}
	eventually(t, d19SigningGovernanceWait(), func() bool {
		var out btc.QueryWithdrawalParamsResponse
		queryD15Proto(t, n, n.nodes[0], 0, &out, "withdrawal-params")
		return !out.Params.Enabled && out.Params.Version == 2
	})
	destination := string(n.coreCall("getnewaddress", "t06-disabled-new-request", "bech32m"))
	bad := submitD15(t, n, buyer, "request-withdrawal", destination, "1000", "500", "500", "--client-id", "99999999999999999999999999999999")
	if bad.Code == 0 {
		t.Fatal("governance stop accepted a new request")
	}
	var list btc.QueryWithdrawalsResponse
	queryD15Proto(t, n, n.nodes[0], 0, &list, "withdrawals", "--owner", buyer.owner)
	if len(list.Requests) != 1 || t06Balance(t, n, buyer.owner, "naxabtc", 0) != 1000 {
		t.Fatal("blocked request changed existing liability")
	}
	n.retain("t06-governance-stop.json.txt", mustJSON(t, bad))
}

func runD19T06TradeAndWithdrawal(t *testing.T, n *validatorNetwork, deposit chainhash.Hash) {
	t.Helper()
	previousCall, previousResult := n.coreCall, n.coreCallResult
	n.coreCall = func(args ...string) []byte {
		if len(args) > 0 && args[0] == "sendrawtransaction" {
			t.Fatal("manual withdrawal broadcast is forbidden in T06")
		}
		return previousCall(args...)
	}
	n.coreCallResult = func(args ...string) ([]byte, error) {
		if len(args) > 0 && args[0] == "sendrawtransaction" {
			return nil, fmt.Errorf("manual withdrawal broadcast is forbidden in T06")
		}
		return previousResult(args...)
	}
	seller := n.nodes[0]
	buyer := newD19AddressUser(t, n, "t06-buyer")
	if t06Balance(t, n, buyer.owner, "naxabtc", 0) != 0 {
		t.Fatal("buyer had seeded BTC")
	}
	t06Send(t, n, seller, "tx", "bank", "send", seller.owner, buyer.owner, "100000000"+assettypes.AssetUsdc.Denom)
	for _, user := range []*voteNode{seller, buyer} {
		t06Send(t, n, user, "tx", "subaccounts", "create-subaccount", "funding")
		t06Send(t, n, user, "tx", "subaccounts", "create-subaccount", "spot")
	}
	move := func(user *voteNode, amount, asset string, deposit bool) {
		t.Helper()
		if deposit {
			t06Send(t, n, user, "tx", "sending", "deposit-to-subaccount", user.owner, user.owner, "1", amount, "--asset-id", asset)
		}
		t06Send(t, n, user, "tx", "sending", "create-transfer", user.owner, "1", user.owner, "2", amount, "--asset-id", asset)
	}
	move(seller, "8000", "2", true)
	move(buyer, "10000000", "0", true)
	epoch := func(user *voteNode, asset string) uint64 {
		var q satypes.QuerySpotOrderEpochResponse
		t06Query(t, n, 0, &q, "subaccounts", "spot-order-epoch", user.owner, "2", asset)
		return q.Epoch
	}
	if os.Getenv("NAXA_D8_T05_MARKET_LIVE") == "1" {
		d8MarketShortProbes(t, n, buyer, epoch(buyer, "0"))
	}
	var latest struct {
		Result struct {
			Block struct{ Header struct{ Time time.Time } }
		}
	}
	if e := rpcJSON(seller.rpc, "/block", &latest); e != nil || latest.Result.Block.Header.Time.IsZero() {
		t.Fatal("latest NAXA block time", e)
	}
	goodTil := strconv.FormatInt(latest.Result.Block.Header.Time.Add(20*time.Minute).Unix(), 10)
	t06Send(t, n, seller, "tx", "clob", "place-spot-order", seller.owner, "2", "1001", "100", "2", "8000", "600", goodTil, "1000", "--order-epoch", fmt.Sprint(epoch(seller, "2")), "--long-term")
	buyHeight := t06Send(t, n, buyer, "tx", "clob", "place-spot-order", buyer.owner, "2", "1002", "100", "1", "4000", "600", goodTil, "1000", "--order-epoch", fmt.Sprint(epoch(buyer, "0")), "--long-term")
	eventually(t, 40*time.Second, func() bool {
		if n.height(n.nodes[0]) < buyHeight+2 {
			return false
		}
		return t06Position(t, n, buyer.owner, 0, 2, 2) == 4000
	})
	water := n.height(n.nodes[0]) - 1
	buyerBase := t06Position(t, n, buyer.owner, water, 2, 2)
	sellerBase := t06Position(t, n, seller.owner, water, 2, 2)
	buyerQuote := t06Position(t, n, buyer.owner, water, 2, 0)
	sellerQuote := t06Position(t, n, seller.owner, water, 2, 0)
	if buyerBase != 4000 || sellerBase != 4000 || buyerQuote != 7597600 || sellerQuote != 2397600 {
		t.Fatalf("trade accounting buyer=%d/%d seller=%d/%d", buyerBase, buyerQuote, sellerBase, sellerQuote)
	}
	prefix := strings.SplitN(seller.owner, "1", 2)[0]
	moduleAddress := func(name string) string {
		a, e := bech32.ConvertAndEncode(prefix, authtypes.NewModuleAddress(name))
		if e != nil {
			t.Fatal(e)
		}
		return a
	}
	fees := t06Balance(t, n, moduleAddress(authtypes.FeeCollectorName), assettypes.AssetUsdc.Denom, water) + t06Balance(t, n, moduleAddress("distribution"), assettypes.AssetUsdc.Denom, water)
	if fees != 4800 {
		t.Fatal("quote fees escaped collector/distribution accounting", fees)
	}
	pool := moduleAddress(satypes.ModuleName)
	if t06Balance(t, n, pool, "naxabtc", water) != 8000 || t06Balance(t, n, pool, assettypes.AssetUsdc.Denom, water) != 9995200 {
		t.Fatal("pool bank and internal positions disagree")
	}
	n.retain("t06-trade-same-height.json.txt", mustJSON(t, map[string]any{"height": water, "buyer": buyer.owner, "seller": seller.owner, "buyer_base": buyerBase, "seller_base": sellerBase, "buyer_quote": buyerQuote, "seller_quote": sellerQuote, "quote_fee": 4800}))
	t07Checkpoint(t, n, "trade", water, 17000, 0)
	t06Send(t, n, seller, "tx", "clob", "cancel-spot-order", seller.owner, "2", "1001", "100", goodTil, "--long-term")
	for _, user := range []*voteNode{seller, buyer} {
		t06Send(t, n, user, "tx", "sending", "create-transfer", user.owner, "2", user.owner, "1", "4000", "--asset-id", "2")
		t06Send(t, n, user, "tx", "sending", "withdraw-from-subaccount", user.owner, "1", user.owner, "4000", "--asset-id", "2")
	}
	if t06Balance(t, n, buyer.owner, "naxabtc", 0) != 4000 || t06Balance(t, n, seller.owner, "naxabtc", 0) != 6000 {
		t.Fatal("spot exit mismatch")
	}
	destination := string(n.coreCall("getnewaddress", "t06-buyer-withdrawal", "bech32m"))
	t07ConcurrentCancellation(t, n, deposit)
	t06Send(t, n, buyer, "tx", "btcbridge", "request-withdrawal", destination, "3000", "2000", "1000", "--client-id", "88888888888888888888888888888888")
	var list btc.QueryWithdrawalsResponse
	queryD15Proto(t, n, n.nodes[0], 0, &list, "withdrawals", "--owner", buyer.owner)
	if len(list.Requests) != 1 {
		t.Fatal("one buyer withdrawal required")
	}
	id := hex.EncodeToString(list.Requests[0].RequestId)
	inputs := filepath.Join(n.work, "t06-inputs.json")
	fixtureJSON(t, inputs, []map[string]any{{"txid": deposit.String(), "vout": 0}})
	requireD15Success(t, submitD15(t, n, seller, "propose-withdrawal-plan", id, inputs, "--fee-rate-sat-vb", "1"))
	var plan btc.QueryWithdrawalPlanResponse
	queryD15Proto(t, n, seller, 0, &plan, "withdrawal-plan", id, "1")
	requireD15Success(t, submitD15(t, n, n.nodes[2], "authorize-withdrawal", id, hex.EncodeToString(plan.Plan.PlanId)))
	var pv btc.QueryWithdrawalPermitResponse
	queryD15Proto(t, n, seller, 0, &pv, "withdrawal-permit", id)
	var permit redemption.SignPermit
	var request redemption.Request
	var p redemption.Plan
	if json.Unmarshal(pv.PermitJson, &permit) != nil || json.Unmarshal(list.Requests[0].ContractJson, &request) != nil || json.Unmarshal(plan.Plan.ContractJson, &p) != nil {
		t.Fatal("contract decode")
	}
	pid := hex.EncodeToString(permit.ID[:])
	if os.Getenv(t07Joint) == "1" {
		runD19SigningUncertainRecovery(t, n, permit, buyer)
	} else {
		requireD15Success(t, submitD15(t, n, n.nodes[2], "start-withdrawal-sign-attempt", pid, "1,2"))
	}
	signed := awaitD19SettlementSignature(t, n, permit, redemption.SigningContract{Version: 2, Request: request, Plan: p})
	if os.Getenv(t07Joint) == "1" {
		t06SetNodeBroadcast(t, n, n.nodes[2], false, true)
	}
	path := filepath.Join(n.work, "t06-signed.tx")
	if e := os.WriteFile(path, signed, 0600); e != nil {
		t.Fatal(e)
	}
	signatureReceipt := submitD15(t, n, n.nodes[2], "submit-withdrawal-signature", pid, path)
	requireD15Success(t, signatureReceipt)
	t07Checkpoint(t, n, "signed", signatureReceipt.Height, 17000, 3000)
	for _, node := range n.nodes {
		if _, e := os.Stat(filepath.Join(node.home, "payment-broadcast")); !os.IsNotExist(e) {
			t.Fatal("default-disabled broadcaster created files", e)
		}
	}
	var initialMempool []string
	if e := json.Unmarshal(n.coreCall("getrawmempool"), &initialMempool); e != nil || len(initialMempool) != 0 {
		t.Fatal("disabled node broadcast or unexpected fixture transaction", e)
	}
	t06DisableNewWithdrawals(t, n, buyer)
	if canceled := submitD15(t, n, buyer, "cancel-withdrawal", id); canceled.Code == 0 {
		t.Fatal("governance stop refunded an already signed payment")
	}
	// Historical delivery must work without local TSS shares being loaded.
	t06SetNodeBroadcast(t, n, seller, true, false)
	txid, e := redemption.UnsignedTxID(signed)
	if e != nil {
		t.Fatal(e)
	}
	eventually(t, 40*time.Second, func() bool { _, e := n.coreCallResult("getmempoolentry", txid.String()); return e == nil })
	// No sendrawtransaction exists in this path: the embedded node owns delivery.
	actual, e := hex.DecodeString(string(n.coreCall("getrawtransaction", txid.String(), "false")))
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(actual, signed) {
		t.Fatal("node sent different signed bytes")
	}
	// Recover the local journal and reread committed Signed without rerunning
	// a signing session. Other validators continue the same chain.
	beforeRestart := n.height(seller)
	n.stop(seller)
	n.start(seller, true)
	eventually(t, 90*time.Second, func() bool { return n.height(seller) > beforeRestart+1 })
	var retained btc.QueryWithdrawalSignedResponse
	queryD15Proto(t, n, seller, 0, &retained, "withdrawal-signed", pid)
	var saved redemption.SignedWithdrawal
	if json.Unmarshal(retained.SignedJson, &saved) != nil || !bytes.Equal(saved.SignedTx, signed) {
		t.Fatal("restart changed committed signed payment")
	}
	// Known transactions may not be requested again; unknown is not a refund.
	t06SetNodeBroadcast(t, n, n.nodes[1], true, true)
	var duplicateJournal []byte
	eventually(t, 40*time.Second, func() bool {
		raw, e := os.ReadFile(filepath.Join(n.nodes[1].home, "payment-broadcast", "journal.json"))
		if e != nil || len(raw) > broadcast.MaxJournalBytes {
			return false
		}
		var state broadcast.JournalState
		if json.Unmarshal(raw, &state) != nil {
			return false
		}
		for _, r := range state.Records {
			if r.PermitID == permit.ID && r.Attempts > 0 && !r.InFlight && (r.Class == "unknown" || r.Class == "written") {
				duplicateJournal = raw
				return true
			}
		}
		return false
	})
	n.retain("t06-second-node-journal.json.txt", duplicateJournal)
	var mempool []string
	if json.Unmarshal(n.coreCall("getrawmempool"), &mempool) != nil || len(mempool) != 1 || mempool[0] != txid.String() {
		t.Fatal("duplicate delivery created another payment", mempool)
	}
	miner := string(n.coreCall("getnewaddress", "t06-miner", "bech32m"))
	var blocks []string
	if e = json.Unmarshal(n.coreCall("generatetoaddress", "1", miner), &blocks); e != nil || len(blocks) != 1 {
		t.Fatal(e)
	}
	blockHash, e := chainhash.NewHashFromStr(blocks[0])
	if e != nil {
		t.Fatal(e)
	}
	rawBlock, e := hex.DecodeString(string(n.coreCall("getblock", blocks[0], "0")))
	if e != nil {
		t.Fatal(e)
	}
	var block wire.MsgBlock
	if e = block.Deserialize(bytes.NewReader(rawBlock)); e != nil {
		t.Fatal(e)
	}
	index, siblings := settlementMerklePath(t, &block, txid)
	requireD15Success(t, submitD15(t, n, n.nodes[2], "submit-headers", string(n.coreCall("getblockheader", blocks[0], "false"))))
	args := []string{"submit-withdrawal-payment", pid, blockHash.String(), strconv.Itoa(index), hex.EncodeToString(signed)}
	for _, h := range siblings {
		args = append(args, h.String())
	}
	shallow := submitD15(t, n, n.nodes[2], args...)
	requireD15Success(t, shallow)
	before := queryD15Snapshot(t, n, shallow.Height, deposit, []uint32{0, 1, 2})
	if before.Supply != 17000 || before.Summary.ReserveSat != 17000 {
		t.Fatal("shallow confirmation burned", before)
	}
	t07Checkpoint(t, n, "shallow", shallow.Height, 17000, 3000)
	for i := 0; i < 2; i++ {
		if e = json.Unmarshal(n.coreCall("generatetoaddress", "1", miner), &blocks); e != nil || len(blocks) != 1 {
			t.Fatal(e)
		}
		requireD15Success(t, submitD15(t, n, n.nodes[2], "submit-headers", string(n.coreCall("getblockheader", blocks[0], "false"))))
		settled := submitD15(t, n, n.nodes[2], args...)
		requireD15Success(t, settled)
		state := queryD15Snapshot(t, n, settled.Height, deposit, []uint32{0, 1, 2})
		if state.Supply != 14000 || state.Summary.ReserveSat != 14000 || state.Summary.UnissuedSat != 0 || state.Summary.Paused {
			t.Fatal("automatic payment settlement", state)
		}
		if t06Balance(t, n, buyer.owner, "naxabtc", settled.Height) != 1000 {
			t.Fatal("buyer final bank balance")
		}
		if state.Balances[seller.owner] != 6000 || state.Balances[n.nodes[1].owner] != 5000 || state.Balances[n.nodes[2].owner] != 2000 {
			t.Fatal("settlement changed another holder's balance", state.Balances)
		}
		var quoteSupply banktypes.QuerySupplyOfResponse
		t06Query(t, n, settled.Height, &quoteSupply, "bank", "total-supply-of", assettypes.AssetUsdc.Denom)
		if quoteSupply.Amount.Amount.Int64() != 100000000 {
			t.Fatal("quote supply changed")
		}
		n.retain(fmt.Sprintf("t06-settlement-kplus-%d.json.txt", i), mustJSON(t, state))
		t07Checkpoint(t, n, fmt.Sprintf("settled-%d", i), settled.Height, 14000, 0)
	}
	t07SettlementReorg(t, n, args, miner, txid)
	n.retain("t06-automatic-payment.json.txt", mustJSON(t, map[string]any{"txid": txid.String(), "buyer": buyer.owner, "initial_btc": 0, "received_from_trade": 4000, "gross_burn": 3000, "final_bank": 1000, "no_manual_payment_rpc": true}))
	var payment wire.MsgTx
	if e = payment.Deserialize(bytes.NewReader(signed)); e != nil {
		t.Fatal(e)
	}
	var changeIndex uint32
	foundChange := false
	for i, out := range payment.TxOut {
		if out.Value == int64(p.ChangeSat) && bytes.Equal(out.PkScript, p.Inputs[0].Script) {
			changeIndex = uint32(i)
			foundChange = true
		}
	}
	if !foundChange || p.ChangeSat != 7000 {
		t.Fatal("expected controlled change missing")
	}
	var physical int64
	for _, op := range []struct {
		id   string
		vout uint32
	}{{deposit.String(), 1}, {deposit.String(), 2}, {txid.String(), changeIndex}} {
		var out struct{ Value json.Number }
		raw := n.coreCall("gettxout", op.id, strconv.FormatUint(uint64(op.vout), 10), "true")
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &out) != nil {
			t.Fatal("missing controlled UTXO", op)
		}
		value, ok := new(big.Rat).SetString(out.Value.String())
		if !ok {
			t.Fatal("bad Core amount")
		}
		value.Mul(value, big.NewRat(100000000, 1))
		if !value.IsInt() || !value.Num().IsInt64() {
			t.Fatal("non-satoshi Core amount")
		}
		physical += value.Num().Int64()
	}
	if physical != 14000 {
		t.Fatal("controlled UTXO and bank supply disagree", physical)
	}
	t06SetNodeBroadcast(t, n, seller, true, true)
	assertD19SharedProcesses(t, n)
	if os.Getenv(t07Joint) == "1" {
		t07MaintainAndSoak(t, n, p, permit)
	}
	if n.d8Indexer != nil {
		finishD8Indexer(t, n)
	}
	t.Log("D19_T06_AUTOMATIC_TRADE_WITHDRAWAL_PASS same_process=true initial_buyer_btc=0 gross_burn=3000 final_supply=14000")
}
