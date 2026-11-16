package bitcoin_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	tssnode "github.com/dydxprotocol/v4-chain/protocol/daemons/tss"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// Core is an isolated regtest broadcaster/material source only. No RPC relay or
// extra resident process is added to deployed nodes by this acceptance fixture.
func runD19WithdrawalSettlement(t *testing.T, n *validatorNetwork, deposit chainhash.Hash, r redemption.Request, p redemption.Plan, permit redemption.SignPermit, signed []byte) {
	t.Helper()
	miner := string(n.coreCall("getnewaddress", "settlement-miner", "bech32m"))
	paymentBlocks := map[chainhash.Hash]string{}
	pay := func(r redemption.Request, p redemption.Plan, permit redemption.SignPermit, signed []byte, expectedSupply int64) chainhash.Hash {
		t.Helper()
		id, err := redemption.UnsignedTxID(signed)
		if err != nil {
			t.Fatal(err)
		}
		// Explicitly query the committed Signed result; never relay process-local
		// bytes that have not yet passed the on-chain contract verifier.
		var stored btc.QueryWithdrawalSignedResponse
		queryD15Proto(t, n, n.nodes[0], 0, &stored, "withdrawal-signed", hex.EncodeToString(permit.ID[:]))
		var result redemption.SignedWithdrawal
		if json.Unmarshal(stored.SignedJson, &result) != nil || !bytes.Equal(result.SignedTx, signed) || result.TxID != id {
			t.Fatal("not the committed Signed payment")
		}
		got := string(n.coreCall("sendrawtransaction", hex.EncodeToString(result.SignedTx)))
		if got != id.String() {
			t.Fatal("broadcast changed txid", got, id)
		}
		var mined []string
		if json.Unmarshal(n.coreCall("generatetoaddress", "1", miner), &mined) != nil || len(mined) != 1 {
			t.Fatal("mine payment")
		}
		blockHash, err := chainhash.NewHashFromStr(mined[0])
		if err != nil {
			t.Fatal(err)
		}
		paymentBlocks[id] = blockHash.String()
		rawBlock, err := hex.DecodeString(string(n.coreCall("getblock", blockHash.String(), "0")))
		if err != nil {
			t.Fatal(err)
		}
		var block wire.MsgBlock
		if err = block.Deserialize(bytes.NewReader(rawBlock)); err != nil {
			t.Fatal(err)
		}
		index, siblings := settlementMerklePath(t, &block, id)
		// Submit actual Bitcoin headers, one host transaction before the proof.
		submitHead := func(hash string) {
			raw := string(n.coreCall("getblockheader", hash, "false"))
			requireD15Success(t, submitD15(t, n, n.nodes[2], "submit-headers", raw))
		}
		submitHead(blockHash.String())
		args := []string{"submit-withdrawal-payment", hex.EncodeToString(permit.ID[:]), blockHash.String(), strconv.Itoa(index), hex.EncodeToString(signed)}
		for _, hash := range siblings {
			args = append(args, hash.String())
		}
		before := queryD15Snapshot(t, n, n.height(n.nodes[0])-1, deposit, []uint32{0, 1, 2})
		shallowTx := submitD15(t, n, n.nodes[2], args...)
		requireD15Success(t, shallowTx)
		shallow := queryD15Snapshot(t, n, shallowTx.Height, deposit, []uint32{0, 1, 2})
		if shallow.Supply != before.Supply || shallow.Summary.ReserveSat != before.Summary.ReserveSat || shallow.Summary.UnissuedSat != before.Summary.UnissuedSat {
			t.Fatal("K-1 burned", before, shallow)
		}
		n.retain(fmt.Sprintf("settlement-%s-kminus.json.txt", id), mustJSON(t, shallow))
		var more []string
		if json.Unmarshal(n.coreCall("generatetoaddress", "1", miner), &more) != nil || len(more) != 1 {
			t.Fatal("mine confirmation")
		}
		submitHead(more[0])
		settledTx := submitD15(t, n, n.nodes[2], args...)
		requireD15Success(t, settledTx)
		atDepth := queryD15Snapshot(t, n, settledTx.Height, deposit, []uint32{0, 1, 2})
		if atDepth.Supply != expectedSupply || before.Supply-atDepth.Supply != int64(r.GrossSat) || atDepth.Summary.ReserveSat != uint64(expectedSupply) || atDepth.Summary.SupplySat != uint64(expectedSupply) || atDepth.Summary.UnissuedSat != 0 || atDepth.Summary.Paused {
			t.Fatal("K burn", before, atDepth)
		}
		n.retain(fmt.Sprintf("settlement-%s-k.json.txt", id), mustJSON(t, atDepth))
		if json.Unmarshal(n.coreCall("generatetoaddress", "1", miner), &more) != nil || len(more) != 1 {
			t.Fatal("mine K+1")
		}
		submitHead(more[0])
		repeatedTx := submitD15(t, n, n.nodes[2], args...)
		requireD15Success(t, repeatedTx)
		after := queryD15Snapshot(t, n, repeatedTx.Height, deposit, []uint32{0, 1, 2})
		if after.Supply != atDepth.Supply || after.Summary.ReserveSat != atDepth.Summary.ReserveSat || after.Summary.UnissuedSat != 0 {
			t.Fatal("K+1 double burn", after)
		}
		n.retain(fmt.Sprintf("settlement-%s-kplus.json.txt", id), mustJSON(t, after))
		return id
	}
	first := pay(r, p, permit, signed, 14000)
	var payment wire.MsgTx
	if payment.Deserialize(bytes.NewReader(signed)) != nil {
		t.Fatal("payment decode")
	}
	change := uint32(0)
	found := false
	for i, out := range payment.TxOut {
		if bytes.Equal(out.PkScript, p.Inputs[0].Script) && uint64(out.Value) == p.ChangeSat {
			change = uint32(i)
			found = true
		}
	}
	if !found {
		t.Fatal("change output")
	}
	// Wait for the node's real P2P scanner and submit its proof. This is evidence,
	// not a credit request: the controlled change must never mint new bank coins.
	height, err := strconv.ParseUint(string(n.coreCall("getblockcount")), 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	scan := exportD15ScanEvidence(t, n, n.nodes[0], first, []uint32{change}, uint32(height+1))
	matched := false
	for _, proof := range scan.Proofs {
		var tx wire.MsgTx
		if tx.Deserialize(bytes.NewReader(proof.RawTx)) == nil && tx.TxHash() == first {
			requireD15Success(t, submitD15Proof(t, n, proof))
			matched = true
			break
		}
	}
	if !matched {
		t.Fatal("P2P scanner omitted change transaction proof")
	}
	before := queryD15Snapshot(t, n, n.height(n.nodes[0])-1, deposit, []uint32{0, 1, 2})
	if before.Supply != 14000 {
		t.Fatal("change minted", before)
	}
	owner := n.nodes[0]
	destination := string(n.coreCall("getnewaddress", "change-redemption", "bech32m"))
	requireD15Success(t, submitD15(t, n, owner, "request-withdrawal", destination, "3000", "2000", "1000", "--client-id", "88888888888888888888888888888888"))
	var list btc.QueryWithdrawalsResponse
	queryD15Proto(t, n, owner, 0, &list, "withdrawals", "--owner", owner.owner)
	var rid []byte
	for _, v := range list.Requests {
		if !bytes.Equal(v.RequestId, r.ID[:]) {
			rid = v.RequestId
			break
		}
	}
	if len(rid) != 32 {
		t.Fatal("second request")
	}
	inputs := filepath.Join(n.work, "settlement-change-input.json")
	fixtureJSON(t, inputs, []map[string]any{{"txid": first.String(), "vout": change}})
	requireD15Success(t, submitD15(t, n, owner, "propose-withdrawal-plan", hex.EncodeToString(rid), inputs, "--fee-rate-sat-vb", "1"))
	var nextPlan btc.QueryWithdrawalPlanResponse
	queryD15Proto(t, n, owner, 0, &nextPlan, "withdrawal-plan", hex.EncodeToString(rid), "1")
	requireD15Success(t, submitD15(t, n, n.nodes[2], "authorize-withdrawal", hex.EncodeToString(rid), hex.EncodeToString(nextPlan.Plan.PlanId)))
	var permitView btc.QueryWithdrawalPermitResponse
	queryD15Proto(t, n, owner, 0, &permitView, "withdrawal-permit", hex.EncodeToString(rid))
	var second redemption.SignPermit
	if json.Unmarshal(permitView.PermitJson, &second) != nil {
		t.Fatal("second permit")
	}
	requireD15Success(t, submitD15(t, n, n.nodes[2], "start-withdrawal-sign-attempt", hex.EncodeToString(second.ID[:]), "1,2"))
	var requestForSigning redemption.Request
	for _, v := range list.Requests {
		if bytes.Equal(v.RequestId, rid) {
			if json.Unmarshal(v.ContractJson, &requestForSigning) != nil {
				t.Fatal("second request contract")
			}
		}
	}
	var planForSigning redemption.Plan
	if json.Unmarshal(nextPlan.Plan.ContractJson, &planForSigning) != nil {
		t.Fatal("second plan contract")
	}
	secondRaw := awaitD19SettlementSignature(t, n, second, redemption.SigningContract{Version: 2, Request: requestForSigning, Plan: planForSigning})
	secondPath := filepath.Join(n.work, "settlement-second.tx")
	if err = os.WriteFile(secondPath, secondRaw, 0600); err != nil {
		t.Fatal(err)
	}
	requireD15Success(t, submitD15(t, n, n.nodes[2], "submit-withdrawal-signature", hex.EncodeToString(second.ID[:]), secondPath))
	var r2 redemption.Request
	var p2 redemption.Plan
	for _, v := range list.Requests {
		if bytes.Equal(v.RequestId, rid) {
			if json.Unmarshal(v.ContractJson, &r2) != nil {
				t.Fatal("second request contract")
			}
		}
	}
	if json.Unmarshal(nextPlan.Plan.ContractJson, &p2) != nil {
		t.Fatal("second plan contract")
	}
	secondID := pay(r2, p2, second, secondRaw, 11000)
	// Real post-settlement fork. Temporarily exclude the SAME payment from the
	// isolated miner's template, without changing its raw transaction or fee.
	n.coreCall("invalidateblock", paymentBlocks[secondID])
	n.coreCall("prioritisetransaction", secondID.String(), "0", "-1000000000")
	var fork []string
	if json.Unmarshal(n.coreCall("generatetoaddress", "4", miner), &fork) != nil || len(fork) != 4 {
		t.Fatal("fork mining")
	}
	args := []string{"submit-headers"}
	for _, hash := range fork {
		args = append(args, string(n.coreCall("getblockheader", hash, "false")))
	}
	forkTx := submitD15(t, n, n.nodes[2], args...)
	requireD15Success(t, forkTx)
	displaced := queryD15Snapshot(t, n, forkTx.Height, deposit, []uint32{0, 1, 2})
	if displaced.Supply != 11000 || displaced.Summary.ReserveSat != 11000-p2.ChangeSat || !displaced.Summary.Paused || displaced.Summary.Reason != "settlement_displaced" {
		t.Fatal("post-settlement fork refunded, reminted or restored original inputs", displaced)
	}
	n.retain("settlement-real-fork-displaced.json.txt", mustJSON(t, displaced))
	// Let the background reconciler run, not only the head callback itself.
	eventually(t, 45*time.Second, func() bool {
		var view btc.QueryReserveSummaryResponse
		queryD15Proto(t, n, n.nodes[0], 0, &view, "reserve-summary")
		return !view.Reconciling
	})
	coordinated := queryD15Snapshot(t, n, n.height(n.nodes[0])-1, deposit, []uint32{0, 1, 2})
	if coordinated.Supply != 11000 || coordinated.Summary.ReserveSat != displaced.Summary.ReserveSat {
		t.Fatal("background reconcile restored settled reserve", coordinated)
	}
	n.retain("settlement-real-fork-coordinated.json.txt", mustJSON(t, coordinated))
	n.coreCall("prioritisetransaction", secondID.String(), "0", "1000000000")
	var restored []string
	if json.Unmarshal(n.coreCall("generatetoaddress", "2", miner), &restored) != nil || len(restored) != 2 {
		t.Fatal("reinclude payment")
	}
	args = []string{"submit-headers"}
	for _, hash := range restored {
		args = append(args, string(n.coreCall("getblockheader", hash, "false")))
	}
	requireD15Success(t, submitD15(t, n, n.nodes[2], args...))
	blockRaw, err := hex.DecodeString(string(n.coreCall("getblock", restored[0], "0")))
	if err != nil {
		t.Fatal(err)
	}
	var restoredBlock wire.MsgBlock
	if err = restoredBlock.Deserialize(bytes.NewReader(blockRaw)); err != nil {
		t.Fatal(err)
	}
	index, siblings := settlementMerklePath(t, &restoredBlock, secondID)
	args = []string{"submit-withdrawal-payment", hex.EncodeToString(second.ID[:]), restored[0], strconv.Itoa(index), hex.EncodeToString(secondRaw)}
	for _, sibling := range siblings {
		args = append(args, sibling.String())
	}
	var restoredTx D15CommandResult
	for i := 0; i < 2; i++ {
		restoredTx = submitD15(t, n, n.nodes[2], args...)
		requireD15Success(t, restoredTx)
	}
	restoredState := queryD15Snapshot(t, n, restoredTx.Height, deposit, []uint32{0, 1, 2})
	if restoredState.Supply != 11000 || restoredState.Summary.ReserveSat != 11000 || restoredState.Summary.Paused {
		t.Fatal("reinclusion changed burn or failed change restore", restoredState)
	}
	n.retain("settlement-real-fork-restored.json.txt", mustJSON(t, restoredState))
	n.stop(owner)
	n.start(owner, true)
	eventually(t, 45*time.Second, func() bool { return n.height(owner) > 0 })
	final := queryD15Snapshot(t, n, n.height(n.nodes[0])-1, deposit, []uint32{0, 1, 2})
	if final.Supply != 11000 {
		t.Fatal("restart changed settlement", final)
	}
	n.retain("settlement-final.json.txt", mustJSON(t, final))
	t.Log("D19_T05_SETTLEMENT_PASS real_three_validators=true K=2 kminus_no_burn=true k_once=true kplus_no_double_burn=true change_redeemed=true real_reorg=true background_reconcile=true reinclusion_no_second_burn=true restart=true")
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Settlement consumes one complete, cryptographically verified quorum result,
// not a requirement that every participant also saves an identical witness.
// A failed pre-Signed attempt may use the protocol's next fresh attempt, never
// resume a failed SDK session. At most three attempts, with public evidence.
func awaitD19SettlementSignature(t *testing.T, n *validatorNetwork, permit redemption.SignPermit, contract redemption.SigningContract) []byte {
	t.Helper()
	for retries := 0; retries < 3; retries++ {
		deadline := time.Now().Add(100 * time.Second)
		for time.Now().Before(deadline) {
			for _, node := range n.nodes[:2] {
				raw, err := os.ReadFile(tssnode.SigningResultPath(filepath.Join(node.home, "tss"), permit.ID))
				if os.IsNotExist(err) {
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				if _, err = redemption.VerifySignedTransaction(contract, raw); err != nil {
					t.Fatal("invalid complete signing result", err)
				}
				n.retain(fmt.Sprintf("settlement-signature-%x-node-%s.hex.txt", permit.ID, node.rpc), []byte(hex.EncodeToString(raw)))
				return raw
			}
			time.Sleep(200 * time.Millisecond)
		}
		for _, node := range n.nodes[:2] {
			paths, err := filepath.Glob(filepath.Join(node.home, "tss", "failure-*.public"))
			if err != nil || len(paths) > 16 {
				t.Fatal("failure evidence budget", err)
			}
			for _, path := range paths {
				body, err := os.ReadFile(path)
				if err != nil || len(body) > 4096 {
					t.Fatal("failure evidence", err)
				}
				n.retain(fmt.Sprintf("settlement-retry-%d-node-%s-%s.json.txt", retries, node.rpc, filepath.Base(path)), body)
			}
		}
		var current btc.QueryWithdrawalSignAttemptResponse
		queryD15Proto(t, n, n.nodes[0], 0, &current, "withdrawal-sign-attempt", hex.EncodeToString(permit.ID[:]))
		var old redemption.SignAttempt
		if json.Unmarshal(current.AttemptJson, &old) != nil || old.Number < 1 || old.Number >= 3 {
			t.Fatal("no complete quorum signature within bounded protocol attempts", string(current.AttemptJson))
		}
		n.retain(fmt.Sprintf("settlement-incomplete-attempt-%x-%d.json.txt", permit.ID, old.Number), current.AttemptJson)
		eventually(t, 3*time.Minute, func() bool { return uint64(n.height(n.nodes[0])) >= old.NotAfterHeight })
		requireD15Success(t, submitD15(t, n, n.nodes[2], "start-withdrawal-sign-attempt", hex.EncodeToString(permit.ID[:]), "1,2"))
		var fresh btc.QueryWithdrawalSignAttemptResponse
		queryD15Proto(t, n, n.nodes[0], 0, &fresh, "withdrawal-sign-attempt", hex.EncodeToString(permit.ID[:]))
		var next redemption.SignAttempt
		if json.Unmarshal(fresh.AttemptJson, &next) != nil || next.Number != old.Number+1 || len(next.SessionIDs) == 0 || len(old.SessionIDs) == 0 || next.SessionIDs[0] == old.SessionIDs[0] {
			t.Fatal("fresh attempt did not get fresh SDK session IDs")
		}
		t.Logf("D19_T05_FRESH_SIGN_ATTEMPT permit=%x previous=%d next=%d old_session_resumed=false", permit.ID, old.Number, next.Number)
	}
	t.Fatal("bounded signing attempts exhausted")
	return nil
}

func settlementMerklePath(t *testing.T, block *wire.MsgBlock, id chainhash.Hash) (int, []chainhash.Hash) {
	t.Helper()
	index := -1
	level := make([]chainhash.Hash, len(block.Transactions))
	for i, tx := range block.Transactions {
		level[i] = tx.TxHash()
		if level[i] == id {
			index = i
		}
	}
	if index < 0 {
		t.Fatal("payment absent from mined block")
	}
	at := index
	var path []chainhash.Hash
	for len(level) > 1 {
		if len(level)%2 != 0 {
			level = append(level, level[len(level)-1])
		}
		path = append(path, level[at^1])
		next := make([]chainhash.Hash, len(level)/2)
		for i := range next {
			pair := append(append([]byte{}, level[2*i][:]...), level[2*i+1][:]...)
			next[i] = chainhash.DoubleHashH(pair)
		}
		level = next
		at /= 2
	}
	if len(level) != 1 || level[0] != block.Header.MerkleRoot {
		t.Fatal("block merkle root mismatch")
	}
	return index, path
}
