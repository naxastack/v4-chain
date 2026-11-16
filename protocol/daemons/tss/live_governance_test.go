package tss

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/cosmos/gogoproto/jsonpb"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/keeper"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (n *liveNetwork) broadcast(signer *liveNode, args ...string) string {
	args = append(args, "--from", "validator", "--keyring-backend", "test", "--home", signer.home, "--chain-id", n.chain, "--node", "tcp://127.0.0.1:"+n.nodes[0].rpc, "--gas", "10000000", "--fees", "250000000000000000adv4tnt", "--broadcast-mode", "sync", "--yes", "--output", "json")
	var tx struct {
		Code uint32 `json:"code"`
		Hash string `json:"txhash"`
		Log  string `json:"raw_log"`
	}
	raw := n.cli(args...)
	if e := json.Unmarshal(raw, &tx); e != nil || tx.Code != 0 || tx.Hash == "" {
		n.t.Fatalf("transaction admission failed: %v %s", e, raw)
	}
	deadline := time.Now().Add(30 * time.Second)
	client := http.Client{Timeout: time.Second}
	for time.Now().Before(deadline) {
		r, e := client.Get("http://127.0.0.1:" + n.nodes[0].rpc + "/tx?hash=0x" + tx.Hash)
		if e == nil {
			var result struct {
				Result *struct {
					Outcome struct {
						Code uint32 `json:"code"`
						Log  string `json:"log"`
					} `json:"tx_result"`
				} `json:"result"`
			}
			_ = json.NewDecoder(r.Body).Decode(&result)
			r.Body.Close()
			if result.Result != nil {
				if result.Result.Outcome.Code != 0 {
					n.t.Fatal("committed transaction failed", result.Result.Outcome.Log)
				}
				return tx.Hash
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	n.t.Fatal("transaction did not commit", tx.Hash)
	return ""
}
func govJSON(t *testing.T, msg proto.Message) json.RawMessage {
	t.Helper()
	s, e := (&jsonpb.Marshaler{OrigName: true}).MarshalToString(msg)
	if e != nil {
		t.Fatal(e)
	}
	var fields map[string]json.RawMessage
	if e = json.Unmarshal([]byte(s), &fields); e != nil {
		t.Fatal(e)
	}
	fields["@type"], _ = json.Marshal("/" + proto.MessageName(msg))
	raw, e := json.Marshal(fields)
	if e != nil {
		t.Fatal(e)
	}
	return raw
}

func (n *liveNetwork) governanceVoters() []*liveNode {
	// Equal-weight fixture: vote with strictly more than two thirds. A fourth
	// redundant CLI vote may arrive after the short test voting period ended.
	count := 2*len(n.nodes)/3 + 1
	return n.nodes[:count]
}
func TestLiveGovernedTSSDKG(t *testing.T) {
	n := newLiveNetwork(t)
	runGovernedDKG(t, n)
}

func runGovernedDKG(t *testing.T, n *liveNetwork) (types.TSSCommittee, dkg.ActivationCertificate) {
	c, cert, taskID, certificate := prepareGovernedDKG(t, n)
	hash := n.broadcast(n.nodes[0], "tx", "btcbridge", "submit-tss-activation", hex.EncodeToString(taskID), hex.EncodeToString(certificate))
	t.Log("ACTIVATION_TX", hash)
	n.waitLocalDKG(t, certificate)
	c.Status = "Active"
	c.Epoch = 1
	c.RootId = append([]byte(nil), cert.Root.RootID[:]...)
	return c, cert
}

func prepareGovernedDKG(t *testing.T, n *liveNetwork) (types.TSSCommittee, dkg.ActivationCertificate, []byte, []byte) {
	prefix := strings.SplitN(n.nodes[0].account, "1", 2)[0]
	authority, e := bech32.ConvertAndEncode(prefix, authtypes.NewModuleAddress("gov"))
	if e != nil {
		t.Fatal(e)
	}
	c := types.TSSCommittee{Version: 1, WalletId: n.wallet, BitcoinGenesis: chaincfg.RegressionNetParams.GenesisHash[:], Algorithm: "secp256k1-schnorr", RequiredSigners: 2, Status: "Uninitialized"}
	m := manifest.Manifest{Version: 1, NetworkID: keeper.TSSNetworkID(n.chain, c.BitcoinGenesis, n.wallet), Operation: manifest.DKG, Attempt: 1, NextEpoch: 1, ProtocolVersion: "/naxa/tss/1.0.0", Limits: manifest.DefaultLimits()}
	_, _ = rand.Read(m.SessionID[:])
	taskID := make([]byte, 32)
	_, _ = rand.Read(taskID)
	for _, v := range n.committee() {
		p := v.member
		c.Members = append(c.Members, p)
		member := manifest.Member{NodeID: p.NodeId, Slot: uint16(p.Slot), PeerID: p.PeerId, DKGAuthPublic: p.DkgAuthPublic, Addresses: p.Addresses}
		copy(member.IdentityPublic[:], p.IdentityPublic)
		m.Next.Members = append(m.Next.Members, member)
		m.Participants = append(m.Participants, manifest.RoleMember{RouteSlot: member.Slot, NodeID: member.NodeID, NextSlot: member.Slot, NewReceiver: true})
	}
	m.Next.RequiredSigners = 2
	manifestRaw, e := json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	task := types.TSSCeremony{TaskId: taskID, Attempt: 1, SessionId: m.SessionID[:], WalletId: n.wallet, Operation: "DKG", Next: &c, Manifest: manifestRaw, ValidFromHeight: 1, ValidUntilHeight: 10000}
	proposal := map[string]any{"messages": []json.RawMessage{govJSON(t, &types.MsgProposeTSSConfig{Authority: authority, Committee: &c}), govJSON(t, &types.MsgAuthorizeTSSCeremony{Authority: authority, Task: &task})}, "metadata": "", "deposit": "1adv4tnt", "title": "Isolated TSS DKG", "summary": "Authorize a test-only embedded DKG", "expedited": false}
	path := filepath.Join(n.work, "proposal.json")
	liveJSON(t, path, proposal)
	hash := n.broadcast(n.nodes[0], "tx", "gov", "submit-proposal", path)
	t.Log("PROPOSAL_TX", hash)
	for _, v := range n.governanceVoters() {
		hash = n.broadcast(v, "tx", "gov", "vote", "1", "yes")
		t.Log("VOTE_TX", hash)
	}
	reader, e := NewStateClient("http://127.0.0.1:" + n.nodes[0].api)
	if e != nil {
		t.Fatal(e)
	}
	defer reader.Close()
	deadline := time.Now().Add(55 * time.Second)
	var certificate []byte
	for time.Now().Before(deadline) {
		all := true
		for _, v := range n.committee() {
			raw, e := os.ReadFile(filepath.Join(v.tssHome, "prepared-"+hex.EncodeToString(taskID)+".public"))
			if e != nil {
				all = false
				break
			}
			if len(certificate) == 0 {
				certificate = raw
			} else if !bytes.Equal(certificate, raw) {
				t.Fatal("participants prepared different certificates")
			}
		}
		if all {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if len(certificate) == 0 {
		t.Fatal("no real DKG prepared certificate; inspect logs", n.work)
	}
	for _, v := range n.committee() {
		raw, e := os.ReadFile(filepath.Join(v.tssHome, "prepared-"+hex.EncodeToString(taskID)+".public"))
		if e != nil || !bytes.Equal(raw, certificate) {
			t.Fatal("missing common preparation", v.member.NodeId, e)
		}
	}
	cert, e := dkg.DecodeActivation(certificate)
	if e != nil {
		t.Fatal(e)
	}
	state, e := reader.State(context.Background(), 0, taskID, 0)
	if e != nil {
		t.Fatal(e)
	}
	if len(state.Tasks) != 1 || state.Tasks[0].Status != "Authorized" {
		t.Fatal("activated without submitted certificate", state)
	}
	t.Logf("REAL_DKG_ROOT=%x EPOCH=%d", cert.Root.RootID, cert.Root.Epoch)
	return c, cert, taskID, certificate
}
func TestLiveTSSActivationSurvivesRestart(t *testing.T) {
	n := newLiveNetworkSized(t, 4, 3)
	prefix := strings.SplitN(n.nodes[0].account, "1", 2)[0]
	authority, e := bech32.ConvertAndEncode(prefix, authtypes.NewModuleAddress("gov"))
	if e != nil {
		t.Fatal(e)
	}
	members := n.committee()
	c := types.TSSCommittee{Version: 1, WalletId: n.wallet, BitcoinGenesis: chaincfg.RegressionNetParams.GenesisHash[:], Algorithm: "secp256k1-schnorr", RequiredSigners: 2, Status: "Uninitialized"}
	m := manifest.Manifest{Version: 1, NetworkID: keeper.TSSNetworkID(n.chain, c.BitcoinGenesis, n.wallet), Operation: manifest.DKG, Attempt: 1, NextEpoch: 1, ProtocolVersion: "/naxa/tss/1.0.0", Limits: manifest.DefaultLimits()}
	_, _ = rand.Read(m.SessionID[:])
	taskID := make([]byte, 32)
	_, _ = rand.Read(taskID)
	for _, v := range members {
		p := v.member
		c.Members = append(c.Members, p)
		member := manifest.Member{NodeID: p.NodeId, Slot: uint16(p.Slot), PeerID: p.PeerId, DKGAuthPublic: p.DkgAuthPublic, Addresses: p.Addresses}
		copy(member.IdentityPublic[:], p.IdentityPublic)
		m.Next.Members = append(m.Next.Members, member)
		m.Participants = append(m.Participants, manifest.RoleMember{RouteSlot: member.Slot, NodeID: member.NodeID, NextSlot: member.Slot, NewReceiver: true})
	}
	m.Next.RequiredSigners = 2
	manifestRaw, e := json.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	task := types.TSSCeremony{TaskId: taskID, Attempt: 1, SessionId: m.SessionID[:], WalletId: n.wallet, Operation: "DKG", Next: &c, Manifest: manifestRaw, ValidFromHeight: 1, ValidUntilHeight: 10000}
	proposal := map[string]any{"messages": []json.RawMessage{govJSON(t, &types.MsgProposeTSSConfig{Authority: authority, Committee: &c}), govJSON(t, &types.MsgAuthorizeTSSCeremony{Authority: authority, Task: &task})}, "metadata": "", "deposit": "1adv4tnt", "title": "Isolated TSS DKG", "summary": "Authorize a test-only embedded DKG", "expedited": false}
	path := filepath.Join(n.work, "proposal.json")
	liveJSON(t, path, proposal)
	hash := n.broadcast(n.nodes[0], "tx", "gov", "submit-proposal", path)
	t.Log("PROPOSAL_TX", hash)
	for _, v := range n.governanceVoters() {
		hash = n.broadcast(v, "tx", "gov", "vote", "1", "yes")
		t.Log("VOTE_TX", hash)
	}
	certificate := n.waitCommonPreparation(t, taskID)
	victim := members[2]
	n.crash(victim)
	hash = n.broadcast(n.nodes[0], "tx", "btcbridge", "submit-tss-activation", hex.EncodeToString(taskID), hex.EncodeToString(certificate))
	t.Log("ACTIVATION_TX", hash)
	n.waitLocalDKG(t, certificate, members[0], members[1])
	n.launch(victim)
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) && n.height(victim) < 2 {
		time.Sleep(time.Second)
	}
	if n.height(victim) < 2 {
		t.Fatal("restarted node did not commit", n.work)
	}
	n.waitLocalDKG(t, certificate, victim)
	n.assertSDKSessionUnchanged(t, victim.tssHome, m.SessionID)
}
func (n *liveNetwork) waitCommonPreparation(t *testing.T, taskID []byte) []byte {
	t.Helper()
	deadline := time.Now().Add(55 * time.Second)
	var certificate []byte
	name := "prepared-" + hex.EncodeToString(taskID) + ".public"
	for time.Now().Before(deadline) {
		all := true
		for _, v := range n.committee() {
			raw, e := os.ReadFile(filepath.Join(v.tssHome, name))
			if e != nil {
				all = false
				break
			}
			if len(certificate) == 0 {
				certificate = raw
			} else if !bytes.Equal(certificate, raw) {
				t.Fatal("participants prepared different certificates")
			}
		}
		if all && len(certificate) > 0 {
			return certificate
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatal("no real DKG prepared certificate; inspect logs", n.work)
	return nil
}
func (n *liveNetwork) waitLocalDKG(t *testing.T, certificate []byte, nodes ...*liveNode) {
	t.Helper()
	cert, e := dkg.DecodeActivation(certificate)
	if e != nil {
		t.Fatal(e)
	}
	if len(nodes) == 0 {
		nodes = n.committee()
	}
	deadline := time.Now().Add(45 * time.Second)
	pending := append([]*liveNode(nil), nodes...)
	for len(pending) > 0 && time.Now().Before(deadline) {
		next := make([]*liveNode, 0, len(pending))
		for _, v := range pending {
			keys, e := keystore.Open(v.tssHome)
			if e != nil {
				next = append(next, v)
				continue
			}
			status, e := keys.Status(cert.Root.RootID)
			_ = keys.Close()
			if e != nil || status.State != keystore.Active || !bytes.Equal(status.Certificate, certificate) || status.Root.RootPoint != cert.Root.RootPoint || status.Root.ChainCode != cert.Root.ChainCode || status.Root.Epoch != cert.Root.Epoch {
				next = append(next, v)
				continue
			}
		}
		pending = next
		if len(pending) > 0 {
			time.Sleep(500 * time.Millisecond)
		}
	}
	if len(pending) > 0 {
		t.Fatal("local share was not activated from the committed certificate", pending[0].member.NodeId, n.work)
	}
}
func (n *liveNetwork) assertSDKSessionUnchanged(t *testing.T, home string, session [32]byte) {
	t.Helper()
	journal, e := store.OpenJournal(home, manifest.DefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	defer journal.Close()
	record, found, e := journal.FindSession(session)
	if e != nil || !found || record.Status != store.Active {
		t.Fatalf("old SDK session was reopened: found=%v status=%d err=%v", found, record.Status, e)
	}
}
