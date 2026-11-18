package bitcoin_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	coredb "github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/keeper"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// E10 uses a real three-validator DKG and governance activation. No user script,
// root secret, or preapproved legacy recipient is seeded into genesis.
func TestLiveD19DerivedAddressRegistration(t *testing.T) {
	if os.Getenv("NAXA_D19_DERIVED_LIVE") != "1" {
		t.Skip("explicit derived-address live admission required")
	}
	t.Setenv("NAXA_D19_EMBED_TSS", "1")
	n := startValidatorNetworkWithSpec(t, validatorNetworkSpec{ChainID: fmt.Sprintf("naxa-d19-derived-%d", time.Now().UnixNano()), Powers: d19AddressPowers(), ShortGovernance: true, DerivedRegistryOnly: true})
	if os.Getenv(t06Live) == "1" {
		for _, node := range n.nodes {
			raw := cli(t, n.bin, "query", "btcbridge", "withdrawal-payment-candidates", "--limit", "8", "--node", "tcp://127.0.0.1:"+node.rpc, "--output", "json")
			n.retain("t06-initial-payment-candidates-"+node.rpc+".json.txt", raw)
		}
	}
	t07Checkpoint(t, n, "empty", 0, 0, 0)
	n.coreCall("createwallet", "d19-derived-external")
	n.coreCall("settxfee", "0.00001000")
	miner := string(n.coreCall("getnewaddress"))
	var hashes []string
	if e := json.Unmarshal(n.coreCall("generatetoaddress", d19InitialBlockCount(), miner), &hashes); e != nil {
		t.Fatal(e)
	}
	args := []string{"submit-headers"}
	for _, h := range hashes {
		args = append(args, string(n.coreCall("getblockheader", h, "false")))
	}
	if os.Getenv("NAXA_D19_DERIVED_MAINTENANCE") != "1" {
		requireD15Success(t, submitD15(t, n, n.nodes[0], args...))
	}
	wallet := bytes.Repeat([]byte{0x42}, 32)
	prefix := strings.SplitN(n.nodes[0].owner, "1", 2)[0]
	authority, e := bech32.ConvertAndEncode(prefix, authtypes.NewModuleAddress("gov"))
	if e != nil {
		t.Fatal(e)
	}
	c := btc.TSSCommittee{Version: 1, WalletId: wallet, BitcoinGenesis: chaincfg.RegressionNetParams.GenesisHash[:], Algorithm: "secp256k1-schnorr", RequiredSigners: 2, Status: "Uninitialized"}
	m := manifest.Manifest{Version: 1, NetworkID: keeper.TSSNetworkID(n.chain, c.BitcoinGenesis, wallet), Operation: manifest.DKG, Attempt: 1, NextEpoch: 1, ProtocolVersion: "/naxa/tss/1.0.0", Limits: manifest.DefaultLimits()}
	if _, e = rand.Read(m.SessionID[:]); e != nil {
		t.Fatal(e)
	}
	taskID := make([]byte, 32)
	if _, e = rand.Read(taskID); e != nil {
		t.Fatal(e)
	}
	for _, node := range n.nodes {
		p := node.tssMember
		c.Members = append(c.Members, p)
		member := manifest.Member{NodeID: p.NodeId, Slot: uint16(p.Slot), PeerID: p.PeerId, DKGAuthPublic: p.DkgAuthPublic, Addresses: p.Addresses}
		copy(member.IdentityPublic[:], p.IdentityPublic)
		m.Next.Members = append(m.Next.Members, member)
		m.Participants = append(m.Participants, manifest.RoleMember{RouteSlot: member.Slot, NodeID: member.NodeID, NextSlot: member.Slot, NewReceiver: true})
	}
	m.Next.RequiredSigners = 2
	raw, e := json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	task := btc.TSSCeremony{TaskId: taskID, Attempt: 1, SessionId: m.SessionID[:], WalletId: wallet, Operation: "DKG", Next: &c, Manifest: raw, ValidFromHeight: 1, ValidUntilHeight: 10000}
	proposal := map[string]any{"messages": []json.RawMessage{d19GovernanceMessage(t, &btc.MsgProposeTSSConfig{Authority: authority, Committee: &c}), d19GovernanceMessage(t, &btc.MsgAuthorizeTSSCeremony{Authority: authority, Task: &task})}, "metadata": "", "deposit": "1adv4tnt", "title": "D19 derived deposit DKG", "summary": "Authorize isolated real DKG", "expedited": false}
	if os.Getenv("NAXA_D19_WITHDRAWAL_LIVE") == "1" || os.Getenv("NAXA_D19_WITHDRAWAL_SIGNING_LIVE") == "1" {
		wp := btc.DefaultWithdrawalParams()
		wp.Enabled = true
		wp.Version = 1
		proposal["messages"] = append(proposal["messages"].([]json.RawMessage), d19GovernanceMessage(t, &btc.MsgConfigureWithdrawalParams{Authority: authority, Params: wp}))
	}
	path := filepath.Join(n.work, "active-proposal.json")
	fixtureJSON(t, path, proposal)
	broadcast := func(node *voteNode, args ...string) {
		hash := n.broadcast(n.nodes[0], node, args)
		eventually(t, 40*time.Second, func() bool { _, ok := n.committed(n.nodes[0], hash); return ok })
		t.Log("D19_DERIVED_GOV_TX", hash)
	}
	broadcast(n.nodes[0], "tx", "gov", "submit-proposal", path)
	for _, node := range n.nodes {
		broadcast(node, "tx", "gov", "vote", "1", "yes")
	}
	name := hex.EncodeToString(taskID)
	eventually(t, d19SigningGovernanceWait(), func() bool {
		var first []byte
		for _, node := range n.nodes {
			cert, e := os.ReadFile(filepath.Join(node.home, "tss", "prepared-"+name+".public"))
			if e != nil {
				return false
			}
			if first == nil {
				first = cert
			} else if !bytes.Equal(first, cert) {
				t.Fatal("shared DKG preparations disagree")
			}
		}
		return len(first) > 0
	})

	certificate, e := os.ReadFile(filepath.Join(n.nodes[0].home, "tss", "prepared-"+name+".public"))
	if e != nil {
		t.Fatal(e)
	}
	activation, e := dkg.DecodeActivation(certificate)
	if e != nil {
		t.Fatal(e)
	}
	requireD15Success(t, submitD15(t, n, n.nodes[0], "submit-tss-activation", name, hex.EncodeToString(certificate)))
	if os.Getenv("NAXA_D19_SIGNING_PREFLIGHT_ONLY") == "1" {
		var walletID [32]byte
		copy(walletID[:], wallet)
		runD19SigningMaintenanceFence(t, n, []redemption.UTXO{{WalletID: walletID}}, redemption.SignPermit{RootID: activation.Root.RootID}, 2, false)
		t.Log("D19_T04_GOVERNANCE_PREFLIGHT_PASS")
		return
	}

	if os.Getenv("NAXA_D19_AUDIT_ONLY") == "1" {
		runD19AddressAuditCLI(t, n)
		t.Log("D19_T02B_AUDIT_ONLY_PASS real_dkg_registry_and_cli=true bank_flow_not_run=true")
		return
	}
	if os.Getenv("NAXA_D19_DELAYED_POLICY_BOOTSTRAP") == "1" {
		waitD19DelayedPolicy(t, n)
	}
	policy := &btc.MsgConfigureTSSAddressPolicy{Authority: authority, WalletId: wallet, RootId: activation.Root.RootID[:], GenerationRule: 1, Enabled: true}
	proposal["messages"] = []json.RawMessage{d19GovernanceMessage(t, policy)}
	proposal["title"] = "D19 derived public root policy"
	path = filepath.Join(n.work, "derived-policy.json")
	fixtureJSON(t, path, proposal)
	broadcast(n.nodes[0], "tx", "gov", "submit-proposal", path)
	for _, node := range n.nodes {
		broadcast(node, "tx", "gov", "vote", "2", "yes")
	}
	eventually(t, d19SigningGovernanceWait(), func() bool {
		var q btc.QueryTSSAddressPolicyResponse
		queryD15Proto(t, n, n.nodes[0], 0, &q, "tss-address-policy")
		return q.Policy != nil && q.Policy.Enabled
	})
	var pendingUser *voteNode
	var pendingAddress btc.DepositAddressView
	if os.Getenv("NAXA_D19_DERIVED_MAINTENANCE") == "1" {
		pendingUser = newD19AddressUser(t, n, "pending-before-head")
		requireD15Success(t, submitD15(t, n, pendingUser, "request-deposit-address"))
		var q btc.QueryDepositAddressResponse
		queryD15Proto(t, n, n.nodes[0], 0, &q, "deposit-address", pendingUser.owner)
		pendingAddress = q.Address
		if pendingAddress.Status != "Requested" || pendingAddress.DisplayAddress != "" {
			t.Fatal("unready derived address exposed", pendingAddress)
		}
		requireD15Success(t, submitD15(t, n, n.nodes[0], args...))
	}
	seen := map[string]bool{}
	var entries []registry.Entry
	for _, node := range n.nodes[:3] {
		requireD15Success(t, submitD15(t, n, node, "request-deposit-address"))
		var q btc.QueryDepositAddressResponse
		queryD15Proto(t, n, n.nodes[0], 0, &q, "deposit-address", node.owner)
		if q.Address.Status != "Requested" && q.Address.Status != "Registered" {
			t.Fatal("not requested", q.Address)
		}
		requireD15Success(t, submitD15(t, n, n.nodes[0], "finalize-derived-deposit-address", strconv.FormatUint(q.Address.RequestId, 10), node.owner))
		queryD15Proto(t, n, n.nodes[0], 0, &q, "deposit-address", node.owner)
		a := q.Address
		if a.Status != "Registered" || len(a.Script) != 34 || a.Script[0] != 0x51 || a.Script[1] != 32 || seen[hex.EncodeToString(a.Script)] {
			t.Fatal("invalid distinct P2TR registration", a)
		}

		expectedIndex := uint64(len(seen))
		if pendingUser != nil {
			expectedIndex++
		}
		if a.Recipient != node.owner || a.RegistryFormat != 2 || a.AllocationIndex != expectedIndex || len(a.DerivationPath) != 2 || a.DerivationPath[0] != 0 || a.DerivationPath[1] != uint32(expectedIndex) || !bytes.Equal(a.RootId, activation.Root.RootID[:]) {
			t.Fatal("derived root/path/owner mismatch", a)
		}
		requireD15Success(t, submitD15(t, n, node, "request-deposit-address"))
		var repeated btc.QueryDepositAddressResponse
		queryD15Proto(t, n, n.nodes[0], 0, &repeated, "deposit-address", node.owner)
		if repeated.Address.RegistrationId != a.RegistrationId || repeated.Address.AllocationIndex != a.AllocationIndex || !bytes.Equal(repeated.Address.Script, a.Script) {
			t.Fatal("repeat request changed permanent address")
		}
		seen[hex.EncodeToString(a.Script)] = true
		entries = append(entries, registry.Entry{Recipient: node.owner, Script: bytes.Clone(a.Script)})
		raw, _ := json.Marshal(a)
		n.retain(fmt.Sprintf("derived-address-%d.json.txt", len(seen)), raw)
		t.Logf("D19_DERIVED_REGISTERED owner=%s registration=%d script=%x", node.owner, a.RegistrationId, a.Script)
	}
	if len(seen) != 3 {
		t.Fatal("three independent derived addresses required")
	}

	// Drain the small pre-deposit registry backfill before creating 101 mature blocks.
	// This does not skip scanning; it avoids six intermediate views each starting
	// their bounded historical work after the unrelated maturity history arrives.
	for _, node := range n.nodes {
		waitD19RegistryReady(t, n, node)
	}
	if os.Getenv("NAXA_D19_DELAYED_POLICY_BOOTSTRAP") == "1" {
		assertD19SharedProcesses(t, n)
		t.Log("D19_DELAYED_POLICY_BOOTSTRAP_PASS")
		return
	}
	if os.Getenv("NAXA_D19_T02A") == "1" {
		runD19ScanStartReorg(t, n, miner)
	}
	id := fundD19DerivedTransaction(t, n, entries)
	n.coreCall("generatetoaddress", "1", miner)
	paymentBlock, parseErr := strconv.ParseUint(string(n.coreCall("getblockcount")), 10, 32)
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	paymentHeight := uint32(paymentBlock)
	evidence := exportD15ScanEvidence(t, n, n.nodes[0], id, nil, paymentHeight+1)
	submitD15Headers(t, n, evidence)
	pending := exportD15ScanEvidence(t, n, n.nodes[0], id, []uint32{0, 1, 2}, paymentHeight+1)
	for i, f := range pending.Facts {
		if f.Identity.AmountSat != []int64{10000, 5000, 2000}[i] || !bytes.Equal(f.Identity.Script, entries[i].Script) {
			t.Fatal("wrong derived pending output", f)
		}
	}
	shift := uint32(0)
	if os.Getenv("NAXA_D19_DERIVED_PRE_CREDIT_REORG") == "1" {
		old := string(n.coreCall("getblockhash", "107"))
		n.coreCall("invalidateblock", old)
		n.coreCall("generateblock", miner, "[]")
		n.coreCall("generatetoaddress", "1", miner)
		if string(n.coreCall("getblockhash", "107")) == old {
			t.Fatal("pre-credit replacement fork missing")
		}
		evidence = exportD15ScanEvidence(t, n, n.nodes[0], id, nil, paymentHeight+2)
		submitD15Headers(t, n, evidence)
		replacement := exportD15ScanEvidence(t, n, n.nodes[0], id, []uint32{0, 1, 2}, paymentHeight+2)
		for _, fact := range replacement.Facts {
			if fact.Position == nil || fact.Position.Height != int64(paymentHeight+1) {
				t.Fatal("pre-credit payment not moved to 108", fact)
			}
		}
		shift = 1
		t.Logf("D19_PRE_CREDIT_REORG_POSITION txid=%s old_height=107 new_height=paymentHeight+1 confirmations=1", id)
	}
	before := queryD15Snapshot(t, n, n.height(n.nodes[0])-1, id, nil)
	if before.Supply != 0 {
		t.Fatal("K-1 deposit minted", before)
	}
	if os.Getenv(t04Live) == "1" {
		d8AuditCheckpoint(t, n, "deposit-shallow", before.Height, 0, 0)
	}
	n.coreCall("generatetoaddress", "1", miner)
	evidence = exportD15ScanEvidence(t, n, n.nodes[0], id, nil, paymentHeight+2+shift)
	submitD15Headers(t, n, evidence)
	evidence = exportD15ScanEvidence(t, n, n.nodes[0], id, []uint32{0, 1, 2}, paymentHeight+2+shift)
	bundle, err := buildD15Bundle(evidence, id, []uint32{0, 1, 2})
	if err != nil {
		t.Fatal(err)
	}
	file := d15BundleFile(t, n, bundle)
	if os.Getenv("NAXA_D19_T02B") == "1" {
		setD19RegistryBudgetLimited(t, n, n.nodes[1], true)
	}
	credited := submitD15(t, n, n.nodes[2], "deposit-btc", file)
	requireD15Success(t, credited)
	if os.Getenv("NAXA_D19_T02B") == "1" {
		t.Log("D19_T02B_BUDGET_FRESH_CREDIT_PASS actual_three_validator_new_issuance_committed=true")
	}
	after := queryD15Snapshot(t, n, credited.Height, id, []uint32{0, 1, 2})
	if after.Supply != 17000 {
		t.Fatal("three-output supply mismatch", after)
	}
	for i, node := range n.nodes[:3] {
		if after.Balances[node.owner] != []int64{10000, 5000, 2000}[i] {
			t.Fatal("derived recipient balance mismatch", after)
		}
	}
	if os.Getenv(t04Live) == "1" {
		d8AuditCheckpoint(t, n, "deposit-credited", credited.Height, 17000, 0)
	}
	duplicate := submitD15(t, n, n.nodes[1], "deposit-btc", file)
	final := queryD15Snapshot(t, n, duplicate.Height, id, []uint32{0, 1, 2})
	if final.Supply != after.Supply {
		t.Fatal("duplicate credit changed supply", final)
	}
	for owner, value := range after.Balances {
		if final.Balances[owner] != value {
			t.Fatal("duplicate credit changed balance", final)
		}
	}
	if os.Getenv(t04Live) == "1" {
		d8AuditCheckpoint(t, n, "deposit-duplicate", duplicate.Height, 17000, 0)
	}
	for label, value := range map[string]any{"before": before, "credited": after, "duplicate": final} {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		n.retain("derived-bank-"+label+".json.txt", raw)
	}

	// K+1 advances the accepted header but must not create a second mint.
	n.coreCall("generatetoaddress", "1", miner)
	evidence = exportD15ScanEvidence(t, n, n.nodes[0], id, nil, paymentHeight+3+shift)
	submitD15Headers(t, n, evidence)
	kplus := queryD15Snapshot(t, n, n.height(n.nodes[0])-1, id, []uint32{0, 1, 2})
	if kplus.Supply != 17000 {
		t.Fatal("K+1 changed supply", kplus)
	}
	for i, node := range n.nodes[:3] {
		var response struct {
			Balances []struct{ Denom, Amount string }
		}
		raw := cli(t, n.bin, "query", "bank", "balances", node.owner, "--node", "tcp://127.0.0.1:"+node.rpc, "--height", strconv.FormatInt(kplus.Height, 10), "--output", "json")
		if err := json.Unmarshal(raw, &response); err != nil {
			t.Fatal(err)
		}
		value := ""
		for _, coin := range response.Balances {
			if coin.Denom == "naxabtc" {
				value = coin.Amount
			}
		}
		if value != []string{"10000", "5000", "2000"}[i] {
			t.Fatal("validator bank query disagrees", node.owner, value)
		}
	}
	raw, err = json.Marshal(kplus)
	if err != nil {
		t.Fatal(err)
	}
	n.retain("derived-bank-kplus.json.txt", raw)
	if os.Getenv(t04Live) == "1" {
		d8AuditCheckpoint(t, n, "deposit-kplus", kplus.Height, 17000, 0)
	}
	if os.Getenv(t06Live) == "1" {
		runD19T06TradeAndWithdrawal(t, n, id)
	}
	if os.Getenv("NAXA_D19_WITHDRAWAL_SIGNING_LIVE") == "1" && os.Getenv(t06Live) != "1" {
		runD19WithdrawalSigning(t, n, id)
	}
	if os.Getenv("NAXA_D19_WITHDRAWAL_LIVE") == "1" {
		runD19WithdrawalPlanning(t, n, id, miner, paymentHeight)
	}
	if pendingUser != nil {
		c.Status = "Active"
		c.Epoch = 1
		c.RootId = activation.Root.RootID[:]
		runD19AddressMaintenance(t, n, c, activation, pendingUser, pendingAddress, miner)
	}
	assertD19SharedProcesses(t, n)
	if os.Getenv("NAXA_D19_DERIVED_ACTIVATION_DISPUTE") == "1" {
		t.Fatal("activation-dispute mode retired; use NAXA_D19_T02A")
	}
	if os.Getenv("NAXA_D19_DERIVED_REORG") == "1" {
		if os.Getenv("NAXA_D19_T02B") == "1" && !d19RegistryBudgetLimited(n.nodes[1]) {
			setD19RegistryBudgetLimited(t, n, n.nodes[1], true)
		}
		runD19DerivedCreditedReorg(t, n, id, after, miner, paymentHeight)
		if os.Getenv("NAXA_D19_T02B") == "1" {
			t.Log("D19_T02B_BUDGET_INDEPENDENT_CREDIT_PASS actual_three_validator_reorg_proof_committed=true")
			setD19RegistryBudgetLimited(t, n, n.nodes[1], false)
		}
	}
	assertD19SharedProcesses(t, n)
	if os.Getenv("NAXA_D19_T02B") == "1" {
		runD19AddressAuditCLI(t, n)
	}
	t.Logf("D19_DERIVED_BANK_PASS txid=%s recipients=3 supply=17000 duplicate_code=%d", id, duplicate.Code)
}

func fundD19DerivedTransaction(t *testing.T, n *validatorNetwork, entries []registry.Entry) chainhash.Hash {
	return fundD19DerivedAmounts(t, n, entries, []int64{10000, 5000, 2000}, 2000)
}
func fundD19DerivedAmounts(t *testing.T, n *validatorNetwork, entries []registry.Entry, amounts []int64, changeAmount int64) chainhash.Hash {
	t.Helper()
	miner := string(n.coreCall("getnewaddress"))
	height, e := strconv.Atoi(string(n.coreCall("getblockcount")))
	if e != nil {
		t.Fatal(e)
	}
	if height < 101 {
		n.coreCall("generatetoaddress", "101", miner)
	}
	external := string(n.coreCall("getnewaddress"))
	prev := string(n.coreCall("sendtoaddress", external, "0.00020000"))
	n.coreCall("generatetoaddress", "1", miner)
	pid, err := chainhash.NewHashFromStr(prev)
	if err != nil {
		t.Fatal(err)
	}
	var change struct {
		Script string `json:"scriptPubKey"`
	}
	if err = json.Unmarshal(n.coreCall("getaddressinfo", external), &change); err != nil {
		t.Fatal(err)
	}
	changeScript, err := hex.DecodeString(change.Script)
	if err != nil {
		t.Fatal(err)
	}
	var funding struct{ Hex string }
	if err = json.Unmarshal(n.coreCall("gettransaction", prev), &funding); err != nil {
		t.Fatal(err)
	}
	fundingRaw, err := hex.DecodeString(funding.Hex)
	if err != nil {
		t.Fatal(err)
	}
	var fundingTx wire.MsgTx
	if err = fundingTx.Deserialize(bytes.NewReader(fundingRaw)); err != nil {
		t.Fatal(err)
	}
	var prevIndex uint32
	found := false
	for i, o := range fundingTx.TxOut {
		if bytes.Equal(o.PkScript, changeScript) && o.Value == 20000 {
			prevIndex = uint32(i)
			found = true
		}
	}
	if !found {
		t.Fatal("funded external prevout missing")
	}
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: *pid, Index: prevIndex}, nil, nil))
	for i, amount := range amounts {
		tx.AddTxOut(wire.NewTxOut(amount, entries[i].Script))
	}
	tx.AddTxOut(wire.NewTxOut(changeAmount, changeScript))
	var buf bytes.Buffer
	_ = tx.Serialize(&buf)
	var signed struct {
		Hex      string
		Complete bool
	}
	if err = json.Unmarshal(n.coreCall("signrawtransactionwithwallet", hex.EncodeToString(buf.Bytes())), &signed); err != nil || !signed.Complete {
		t.Fatal("wallet signing", err)
	}
	id, err := chainhash.NewHashFromStr(string(n.coreCall("sendrawtransaction", signed.Hex)))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := hex.DecodeString(signed.Hex)
	if err != nil {
		t.Fatal(err)
	}
	var actual wire.MsgTx
	if err = actual.Deserialize(bytes.NewReader(raw)); err != nil || actual.TxHash() != *id {
		t.Fatal("signed payment mismatch", err)
	}
	var outputTotal int64
	for _, output := range actual.TxOut {
		outputTotal += output.Value
	}
	if len(actual.TxIn) != 1 || len(actual.TxOut) != len(amounts)+1 || outputTotal != 19000 {
		t.Fatal("payment conservation")
	}
	n.retain(fmt.Sprintf("derived-payment-%s.hex.txt", id), []byte(signed.Hex))
	return *id
}

// E12 keeps activation checkpoint 4 intact but replaces credited inclusion 107.
// Empty replacement 107 forces the exact same transaction into new height 108.
func runD19DerivedCreditedReorg(t *testing.T, n *validatorNetwork, id chainhash.Hash, before D15Snapshot, miner string, paymentHeight uint32) {
	t.Helper()
	old := string(n.coreCall("getblockhash", strconv.FormatUint(uint64(paymentHeight), 10)))
	n.coreCall("invalidateblock", old)
	n.coreCall("generateblock", miner, "[]")
	n.coreCall("generatetoaddress", "4", miner)
	if string(n.coreCall("getblockhash", strconv.FormatUint(uint64(paymentHeight), 10))) == old {
		t.Fatal("missing real replacement fork")
	}
	evidence := exportD15ScanEvidence(t, n, n.nodes[0], id, nil, paymentHeight+5)
	height := submitD15Headers(t, n, evidence)
	loss := queryD15Snapshot(t, n, height, id, []uint32{0, 1, 2})
	if loss.Supply != 17000 || loss.Summary.ReserveSat != 0 || loss.Summary.DeficitSat != 17000 || !loss.Summary.Paused {
		t.Fatal("derived credited fork loss failed to preserve liabilities", loss)
	}
	evidence = exportD15ScanEvidence(t, n, n.nodes[0], id, []uint32{0, 1, 2}, paymentHeight+5)
	bundle, e := buildD15Bundle(evidence, id, []uint32{0, 1, 2})
	if e != nil {
		t.Fatal(e)
	}
	if len(bundle.Credits) != 3 || len(bundle.Proofs) == 0 {
		t.Fatal("missing re-inclusion proofs")
	}
	result := submitD15(t, n, n.nodes[2], "deposit-btc", d15BundleFile(t, n, bundle))
	requireD15Success(t, result)
	restored := queryD15Snapshot(t, n, result.Height, id, []uint32{0, 1, 2})
	if restored.Supply != 17000 || restored.Summary.ReserveSat != 17000 || restored.Summary.DeficitSat != 0 || restored.Summary.Paused || restored.Summary.Reconciling {
		t.Fatal("derived source restoration failed", restored)
	}
	for i, c := range restored.Credits {
		oldCredit := before.Credits[i].Credit
		if c.Credit == nil || oldCredit == nil || c.Credit.JournalId != oldCredit.JournalId || c.Credit.Height != oldCredit.Height {
			t.Fatal("reorg replaced permanent credit", i, c)
		}
	}
	for owner, value := range before.Balances {
		if restored.Balances[owner] != value {
			t.Fatal("reorg changed bank balance", owner)
		}
	}
	var events []struct{ Type string }
	if e = json.Unmarshal(result.Events, &events); e != nil {
		t.Fatal(e)
	}
	for _, event := range events {
		if event.Type == "btc_deposit_credited" {
			t.Fatal("re-inclusion minted twice")
		}
	}
	for label, value := range map[string]any{"loss": loss, "restored": restored} {
		raw, e := json.Marshal(value)
		if e != nil {
			t.Fatal(e)
		}
		n.retain("derived-reorg-"+label+".json.txt", raw)
	}
	t.Logf("D19_DERIVED_REORG_PASS txid=%s old_height=%d new_height=%d supply=17000 liabilities_preserved=true", id, paymentHeight, paymentHeight+1)
}

func d19AddressPowers() []int64 {
	if os.Getenv("NAXA_D19_DERIVED_MAINTENANCE") == "1" {
		return []int64{1, 1, 1, 1}
	}
	return []int64{1, 1, 1}
}

func d19InitialBlockCount() string {
	if os.Getenv("NAXA_D19_T02A") == "1" {
		return "8"
	}
	return "4"
}

func runD19AddressAuditCLI(t *testing.T, n *validatorNetwork) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	target := filepath.Join(n.work, "address-audit.json")
	args := []string{"export-btc-address-audit", "--home", n.nodes[0].home, "--output", target}
	running, e := runD15Command(ctx, n.bin, args...)
	if e == nil && running.Exit == 0 {
		t.Fatal("live DB audit unexpectedly succeeded", running)
	}
	if _, e = os.Stat(target); !os.IsNotExist(e) {
		t.Fatal("live audit published output", e)
	}
	auditHeight := n.height(n.nodes[0])
	for _, node := range n.nodes {
		n.stop(node)
	}
	result, e := runD15Command(ctx, n.bin, args...)
	if e != nil || result.Exit != 0 {
		t.Fatal("stopped-node audit failed", result, e)
	}
	raw, e := os.ReadFile(target)
	if e != nil {
		t.Fatal(e)
	}
	n.retain("t02b-address-audit.json.txt", raw)
	fixed := filepath.Join(n.work, "address-audit-fixed.json")
	fixedResult, e := runD15Command(ctx, n.bin, "export-btc-address-audit", "--home", n.nodes[0].home, "--height", strconv.FormatInt(auditHeight, 10), "--output", fixed)
	if e != nil || fixedResult.Exit != 0 {
		t.Fatal("explicit-height audit failed", fixedResult, e)
	}
	fixedRaw, e := os.ReadFile(fixed)
	if e != nil || !bytes.Equal(raw, fixedRaw) {
		t.Fatal("fixed-height public registry differs", e)
	}
	n.retain("t02b-address-audit-fixed.json.txt", fixedRaw)

	db, e := coredb.Open(filepath.Join(n.work, "audit-check-db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if e = registry.ImportDerivedState(db, raw); e != nil {
		t.Fatal("audit rows failed independent verification", e)
	}
	summary, e := registry.AuditDerivedState(ctx, db)
	if e != nil || summary.Requests != 3 || summary.Registrations != 3 {
		t.Fatal(summary, e)
	}
	t.Logf("D19_T02B_OFFLINE_AUDIT_PASS requests=%d registrations=%d rows=%d bytes=%d live_home_rejected=true", summary.Requests, summary.Registrations, summary.Rows, len(raw))
}

func d19RegistryBudgetLimited(node *voteNode) bool {
	for _, a := range node.args {
		if a == "--btc-observer-registry-max-bytes=256" {
			return true
		}
	}
	return false
}
func waitD19RegistryBudgetPause(t *testing.T, node *voteNode) {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		raw, e := os.ReadFile(node.logPath)
		if e != nil {
			t.Fatal(e)
		}
		p, ok := latestD19Observer(raw, node.process.Process.Pid)
		if ok && p.Phase == "failed" {
			t.Fatal(p)
		}
		if ok && p.Phase == "waiting_registry_budget" {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("expected local registry budget wait did not appear")
}
func setD19RegistryBudgetLimited(t *testing.T, n *validatorNetwork, node *voteNode, limited bool) {
	t.Helper()
	at := n.height(node)
	n.stop(node)
	if limited {
		node.args = append(node.args, "--btc-observer-registry-max-bytes=256")
	} else {
		args := node.args[:0]
		for _, a := range node.args {
			if a != "--btc-observer-registry-max-bytes=256" {
				args = append(args, a)
			}
		}
		node.args = args
	}
	n.start(node, true)
	eventually(t, 90*time.Second, func() bool { return n.height(node) > at })
	if limited {
		waitD19RegistryBudgetPause(t, node)
		t.Log("D19_T02B_REGISTRY_BUDGET_WAIT_PASS local_bytes=256")
	} else {
		waitD15Progress(t, node, uint32MustCoreHeight(t, n)+1, func(p liveProgress) bool { return p.Phase == "waiting_transport" })
		t.Log("D19_T02B_REGISTRY_BUDGET_RESUME_PASS")
	}
}
func uint32MustCoreHeight(t *testing.T, n *validatorNetwork) uint32 {
	t.Helper()
	v, e := strconv.ParseUint(string(n.coreCall("getblockcount")), 10, 32)
	if e != nil {
		t.Fatal(e)
	}
	return uint32(v)
}

func TestLiveD19AddressAuditCLI(t *testing.T) {
	if os.Getenv("NAXA_D19_AUDIT_CLI_LIVE") != "1" {
		t.Skip("explicit stopped-node audit admission required")
	}
	t.Setenv("NAXA_D19_DERIVED_LIVE", "1")
	t.Setenv("NAXA_D19_AUDIT_ONLY", "1")
	t.Setenv("NAXA_D19_T02A", "1")
	t.Setenv("NAXA_D19_DERIVED_MAINTENANCE", "0")
	TestLiveD19DerivedAddressRegistration(t)
}

// Explicit metadata queries add real CLI round trips under constrained CPU.
// T04 gets a wider isolated voting window, not different production governance.
func d19SigningGovernanceWait() time.Duration {
	if os.Getenv("NAXA_D8_INDEXER_LIVE") == "1" {
		return 8 * time.Minute
	}
	if os.Getenv("NAXA_D19_WITHDRAWAL_SIGNING_LIVE") == "1" {
		return 3 * time.Minute
	}
	return time.Minute
}
