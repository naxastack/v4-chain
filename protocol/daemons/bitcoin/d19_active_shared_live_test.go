package bitcoin_test

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/cosmos/gogoproto/jsonpb"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/keeper"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func d19GovernanceMessage(t *testing.T, m proto.Message) json.RawMessage {
	t.Helper()
	s, e := (&jsonpb.Marshaler{OrigName: true}).MarshalToString(m)
	if e != nil {
		t.Fatal(e)
	}
	var fields map[string]json.RawMessage
	if e = json.Unmarshal([]byte(s), &fields); e != nil {
		t.Fatal(e)
	}
	fields["@type"], _ = json.Marshal("/" + proto.MessageName(m))
	raw, e := json.Marshal(fields)
	if e != nil {
		t.Fatal(e)
	}
	return raw
}

// Only Bitcoin progress has these fields. TSS_STATE uses the same PID and
// phase keys and must not overwrite the observer's last progress observation.
func waitD19BitcoinProgress(t *testing.T, node *voteNode, want uint32) {
	t.Helper()
	eventually(t, 90*time.Second, func() bool {
		raw, e := os.ReadFile(node.logPath)
		if e != nil {
			return false
		}
		var last liveProgress
		for _, line := range bytes.Split(raw, []byte{'\n'}) {
			var fields map[string]json.RawMessage
			if json.Unmarshal(line, &fields) != nil || fields["indexed_next"] == nil {
				continue
			}
			var p liveProgress
			if json.Unmarshal(line, &p) == nil && p.PID == node.process.Process.Pid {
				last = p
			}
		}
		return last.Next >= want || last.Published >= want
	})
	t.Logf("D19_ACTIVE_OBSERVER_PROGRESS pid=%d next_or_published_at_least=%d", node.process.Process.Pid, want)
}

func TestLiveD19ActiveTSSObserverTimeout(t *testing.T) {
	if os.Getenv("NAXA_D19_ACTIVE_SHARED") != "1" {
		t.Skip("explicit active shared-process admission required")
	}
	t.Setenv("NAXA_D19_EMBED_TSS", "1")
	n := startValidatorNetworkWithSpec(t, validatorNetworkSpec{ChainID: fmt.Sprintf("naxa-d19-active-%d", time.Now().UnixNano()), Powers: []int64{1, 1, 1}, SeedRegistration: true, ShortGovernance: true})
	n.coreCall("createwallet", "d19-active-miner")
	miner := string(n.coreCall("getnewaddress"))
	mine := func(count int) uint32 {
		var hashes []string
		if e := json.Unmarshal(n.coreCall("generatetoaddress", fmt.Sprint(count), miner), &hashes); e != nil {
			t.Fatal(e)
		}
		args := []string{"submit-headers"}
		for _, hash := range hashes {
			args = append(args, string(n.coreCall("getblockheader", hash, "false")))
		}
		tx := n.send(n.nodes[0], args...)
		eventually(t, 40*time.Second, func() bool { _, ok := n.committed(n.nodes[0], tx); return ok })
		var height uint32
		if _, e := fmt.Sscan(string(n.coreCall("getblockcount")), &height); e != nil {
			t.Fatal(e)
		}
		return height
	}
	mine(4)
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
	proposal := map[string]any{"messages": []json.RawMessage{d19GovernanceMessage(t, &btc.MsgProposeTSSConfig{Authority: authority, Committee: &c}), d19GovernanceMessage(t, &btc.MsgAuthorizeTSSCeremony{Authority: authority, Task: &task})}, "metadata": "", "deposit": "1adv4tnt", "title": "Isolated active TSS observer timeout", "summary": "Exercise owned timeout without activating a root", "expedited": false}
	path := filepath.Join(n.work, "active-proposal.json")
	fixtureJSON(t, path, proposal)
	broadcast := func(node *voteNode, args ...string) {
		hash := n.broadcast(n.nodes[0], node, args)
		eventually(t, 40*time.Second, func() bool { _, ok := n.committed(n.nodes[0], hash); return ok })
		t.Log("D19_ACTIVE_GOV_TX", hash)
	}
	broadcast(n.nodes[0], "tx", "gov", "submit-proposal", path)
	for _, node := range n.nodes {
		broadcast(node, "tx", "gov", "vote", "1", "yes")
	}
	name := hex.EncodeToString(taskID)
	eventually(t, 60*time.Second, func() bool {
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
	// The real SDK remains active in its chain-activation gate. Do not submit the
	// certificate. Advance Bitcoin while that same node process owns the SDK.
	during := mine(3)
	for _, node := range n.nodes {
		waitD19BitcoinProgress(t, node, during-1)
	}
	for _, node := range n.nodes {
		eventually(t, 75*time.Second, func() bool {
			raw, e := os.ReadFile(filepath.Join(node.home, "tss", "failure-"+name+".public"))
			if e != nil {
				return false
			}
			var report struct{ Stage, Code string }
			if json.Unmarshal(raw, &report) != nil {
				return false
			}
			if report.Code != "deadline" {
				t.Fatalf("unexpected active shared failure: %+v", report)
			}
			return true
		})
	}
	before := n.height(n.nodes[0])
	after := mine(3)
	for _, node := range n.nodes {
		waitD19BitcoinProgress(t, node, after-1)
		children, e := os.ReadFile(fmt.Sprintf("/proc/%d/task/%d/children", node.process.Process.Pid, node.process.Process.Pid))
		if e != nil || len(bytes.TrimSpace(children)) != 0 {
			t.Fatal("shared node exited or spawned resident children", e)
		}
	}
	if n.height(n.nodes[0]) <= before {
		t.Fatal("consensus stopped after TSS timeout")
	}
	var state btc.QueryTSSStateResponse
	response := cli(t, n.bin, "query", "btcbridge", "tss-state", "--task-id", name, "--wallet-id", hex.EncodeToString(wallet), "--node", "tcp://127.0.0.1:"+n.nodes[0].rpc, "--output", "json")
	if e = (&jsonpb.Unmarshaler{}).Unmarshal(strings.NewReader(string(response)), &state); e != nil || len(state.Tasks) != 1 || state.Tasks[0].Status != "Authorized" || state.Current != nil {
		t.Fatal("timeout activated or changed chain authorization", e)
	}
	for _, node := range n.nodes {
		n.stop(node)
	}
	for _, node := range n.nodes {
		journal, e := store.OpenJournal(filepath.Join(node.home, "tss"), manifest.DefaultLimits())
		if e != nil {
			t.Fatal(e)
		}
		record, found, e := journal.FindSession(m.SessionID)
		closeErr := journal.Close()
		if e != nil || closeErr != nil || !found || (record.Status != store.Failed && record.Status != store.Interrupted) {
			t.Fatal("timeout did not consume original SDK session", e, closeErr, found, record.Status)
		}
	}
	t.Logf("D19_ACTIVE_SHARED_TIMEOUT_PASS task=%s btc_during=%d btc_after=%d no_activation=true no_sdk_replay=true", name, during, after)
}
