package tss

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (n *liveNetwork) authority(t *testing.T) string {
	t.Helper()
	prefix := strings.SplitN(n.nodes[0].account, "1", 2)[0]
	a, e := bech32.ConvertAndEncode(prefix, authtypes.NewModuleAddress("gov"))
	if e != nil {
		t.Fatal(e)
	}
	return a
}
func (n *liveNetwork) govern(t *testing.T, id int, messages ...proto.Message) {
	t.Helper()
	var encoded []json.RawMessage
	for _, m := range messages {
		encoded = append(encoded, govJSON(t, m))
	}
	p := map[string]any{"messages": encoded, "metadata": "", "deposit": "1adv4tnt", "title": fmt.Sprintf("Isolated TSS maintenance %d", id), "summary": "Test-only public committee authorization", "expedited": false}
	path := filepath.Join(n.work, fmt.Sprintf("proposal-%d.json", id))
	liveJSON(t, path, p)
	t.Log("PROPOSAL_TX", n.broadcast(n.nodes[0], "tx", "gov", "submit-proposal", path))
	// Three equal-weight validators exceed 2/3 in the four-validator fixture.
	voters := n.nodes
	if len(voters) > 3 {
		voters = voters[:3]
	}
	for _, v := range voters {
		t.Log("VOTE_TX", n.broadcast(v, "tx", "gov", "vote", fmt.Sprint(id), "yes"))
	}
}

// Match the D18 planner: old dealers in old-slot order, followed by new-only
// receivers in next-slot order. Routing slots are not cryptographic share slots.
func maintenanceRoles(old, next manifest.Committee) []manifest.RoleMember {
	var roles []manifest.RoleMember
	for _, member := range old.Members {
		r := manifest.RoleMember{RouteSlot: uint16(len(roles) + 1), NodeID: member.NodeID, OldSlot: member.Slot, OldDealer: true}
		for _, receiver := range next.Members {
			if receiver.NodeID == member.NodeID {
				r.NewReceiver = true
				r.NextSlot = receiver.Slot
			}
		}
		roles = append(roles, r)
	}
	for _, receiver := range next.Members {
		found := false
		for _, r := range roles {
			if r.NodeID == receiver.NodeID {
				found = true
			}
		}
		if !found {
			roles = append(roles, manifest.RoleMember{RouteSlot: uint16(len(roles) + 1), NodeID: receiver.NodeID, NextSlot: receiver.Slot, NewReceiver: true})
		}
	}
	return roles
}
func (n *liveNetwork) waitPreparedParticipants(t *testing.T, taskID []byte, m manifest.Manifest) []byte {
	t.Helper()
	deadline := time.Now().Add(70 * time.Second)
	name := "prepared-" + hex.EncodeToString(taskID) + ".public"
	for time.Now().Before(deadline) {
		var certificate []byte
		all := true
		for _, p := range m.Participants {
			var node *liveNode
			for _, v := range n.nodes {
				if v.member.NodeId == p.NodeID {
					node = v
					break
				}
			}
			if node == nil {
				t.Fatal("missing fixture participant", p.NodeID)
			}
			raw, e := os.ReadFile(filepath.Join(node.tssHome, name))
			if e != nil {
				all = false
				break
			}
			if certificate == nil {
				certificate = raw
			} else if !bytes.Equal(certificate, raw) {
				t.Fatal("maintenance certificates disagree")
			}
		}
		if all && len(certificate) > 0 {
			return certificate
		}
		time.Sleep(200 * time.Millisecond)
	}
	for _, node := range n.nodes {
		if raw, err := os.ReadFile(filepath.Join(node.tssHome, "failure-"+hex.EncodeToString(taskID)+".public")); err == nil {
			t.Logf("MAINTENANCE_FAILURE node=%s report=%s", node.member.NodeId, raw)
		}
	}
	t.Fatal("maintenance did not prepare", n.work)
	return nil
}
func (n *liveNetwork) waitLocalMaintenance(t *testing.T, cert maintenance.Certificate) {
	t.Helper()
	deadline := time.Now().Add(45 * time.Second)
	last := make(map[string]string)
	verified := make(map[string]bool)
	for time.Now().Before(deadline) {
		all := true
		for _, p := range cert.Manifest.Participants {
			if verified[p.NodeID] {
				continue
			}
			var node *liveNode
			for _, v := range n.nodes {
				if v.member.NodeId == p.NodeID {
					node = v
					break
				}
			}
			if node == nil {
				t.Fatal("missing fixture participant")
			}
			keys, e := keystore.Open(node.tssHome)
			if e != nil {
				last[p.NodeID] = fmt.Sprint("open: ", e)
				all = false
				continue
			}
			status, e := keys.CurrentStatus(cert.Next.RootID)
			closeErr := keys.Close()
			if e != nil || closeErr != nil {
				last[p.NodeID] = fmt.Sprint("status: ", e, " close: ", closeErr)
				all = false
				continue
			}
			current, e := status.History.Current()
			if e != nil || current.Epoch != cert.Next.Epoch || status.Blocked || current.RootPoint != cert.Next.RootPoint || current.ChainCode != cert.Next.ChainCode {
				last[p.NodeID] = fmt.Sprintf("epoch=%d expected=%d blocked=%t point_equal=%t code_equal=%t err=%v", current.Epoch, cert.Next.Epoch, status.Blocked, current.RootPoint == cert.Next.RootPoint, current.ChainCode == cert.Next.ChainCode, e)
				all = false
			} else {
				verified[p.NodeID] = true
			}
		}
		if all {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatal("local maintenance activation did not complete", n.work, last)
}

func TestLiveGovernedTSSMaintenance(t *testing.T) {
	n := newLiveNetworkSized(t, 4, 4)
	current, initial := runGovernedDKG(t, n)
	root := initial.Root
	var final maintenance.Certificate
	for step, spec := range []struct {
		operation manifest.Operation
		members   []int
		required  uint32
	}{
		{manifest.Refresh, []int{0, 1, 2, 3}, 2},
		{manifest.Reshare, []int{0, 1, 2}, 2},
		{manifest.Reshare, []int{0, 1, 3}, 2},
		{manifest.Reshare, []int{0, 1, 2, 3}, 3},
		{manifest.Reshare, []int{0, 1, 2}, 2},
	} {
		next := types.TSSCommittee{Version: current.Version + 1, WalletId: n.wallet, BitcoinGenesis: current.BitcoinGenesis, Algorithm: current.Algorithm, RequiredSigners: spec.required, Epoch: current.Epoch + 1, RootId: append([]byte(nil), root.RootID[:]...), Status: "Candidate"}
		m := manifest.Manifest{Version: 1, NetworkID: initial.Manifest.NetworkID, Operation: spec.operation, Attempt: 1, OldEpoch: current.Epoch, NextEpoch: next.Epoch, RootPoint: root.RootPoint[:], ChainCode: root.ChainCode[:], ProtocolVersion: "/naxa/tss/1.0.0", Limits: manifest.DefaultLimits()}
		_, _ = rand.Read(m.SessionID[:])
		taskID := make([]byte, 32)
		_, _ = rand.Read(taskID)
		member := func(p types.TSSMember) manifest.Member {
			v := manifest.Member{NodeID: p.NodeId, Slot: uint16(p.Slot), PeerID: p.PeerId, DKGAuthPublic: p.DkgAuthPublic, Addresses: p.Addresses}
			copy(v.IdentityPublic[:], p.IdentityPublic)
			return v
		}
		for _, p := range current.Members {
			m.Old.Members = append(m.Old.Members, member(p))
		}
		m.Old.RequiredSigners = uint16(current.RequiredSigners)
		for i, index := range spec.members {
			p := n.nodes[index].member
			p.Slot = uint32(i + 1)
			next.Members = append(next.Members, p)
			m.Next.Members = append(m.Next.Members, member(p))
		}
		m.Next.RequiredSigners = uint16(spec.required)
		m.Participants = maintenanceRoles(m.Old, m.Next)
		if e := m.ValidateTransport(); e != nil {
			t.Fatal("invalid maintenance fixture", step, e)
		}
		raw, e := json.Marshal(m)
		if e != nil {
			t.Fatal(e)
		}
		operation := "Reshare"
		if spec.operation == manifest.Refresh {
			operation = "Refresh"
		}
		task := types.TSSCeremony{TaskId: taskID, Attempt: 1, SessionId: m.SessionID[:], WalletId: n.wallet, Operation: operation, OldVersion: current.Version, Next: &next, Manifest: raw, ValidFromHeight: 1, ValidUntilHeight: 10000}
		n.govern(t, step+2, &types.MsgProposeTSSConfig{Authority: n.authority(t), Committee: &next, ExpectedVersion: current.Version}, &types.MsgAuthorizeTSSCeremony{Authority: n.authority(t), Task: &task})
		certRaw := n.waitPreparedParticipants(t, taskID, m)
		var cert maintenance.Certificate
		if e = maintenance.Decode(certRaw, &cert, maintenance.MaxCertificateBytes); e != nil {
			t.Fatal(e)
		}
		if _, e = cert.Canonical(); e != nil {
			t.Fatal(e)
		}
		reader, e := NewStateClient("http://127.0.0.1:" + n.nodes[0].api)
		if e != nil {
			t.Fatal(e)
		}
		state, e := reader.State(context.Background(), 0, taskID, 0)
		reader.Close()
		if e != nil || len(state.Tasks) != 1 || state.Tasks[0].Status != "Authorized" {
			t.Fatal("premature maintenance activation", e)
		}
		var recovering []string
		if step == 4 {
			n.crash(n.nodes[2])
			recovering = []string{n.nodes[2].member.NodeId}
			t.Log("MAINTENANCE_PREPARED_NODE_KILLED", recovering[0])
		}
		t.Log("MAINTENANCE_ACTIVATION_TX", n.broadcast(n.nodes[0], "tx", "btcbridge", "submit-tss-activation", hex.EncodeToString(taskID), hex.EncodeToString(certRaw)))
		n.waitResourceCompletion(t, taskID, m, recovering...)
		if len(recovering) != 0 {
			at := n.height(n.nodes[0])
			n.launch(n.nodes[2])
			deadline := time.Now().Add(90 * time.Second)
			for time.Now().Before(deadline) && n.height(n.nodes[2]) < at+20 {
				time.Sleep(300 * time.Millisecond)
			}
			if n.height(n.nodes[2]) < at+20 {
				t.Fatal("maintenance recovery node did not replay committed blocks")
			}
			n.assertSDKSessionUnchanged(t, n.nodes[2].tssHome, m.SessionID)
			t.Logf("MAINTENANCE_ORIGINAL_SESSION_REPLAY node=%s epoch=%d before_height=%d replay_height=%d", recovering[0], m.NextEpoch, at, n.height(n.nodes[2]))
		}
		final = cert
		if cert.Next.RootID != root.RootID || cert.Next.RootPoint != root.RootPoint || cert.Next.ChainCode != root.ChainCode {
			t.Fatal("maintenance changed wallet")
		}
		for index := uint32(0); index < 10; index++ {
			a, e := bitcoin.DerivePath(bitcoin.PublicRoot{Point: root.RootPoint, ChainCode: root.ChainCode}, []uint32{0, index})
			if e != nil {
				t.Fatal(e)
			}
			b, e := bitcoin.DerivePath(bitcoin.PublicRoot{Point: cert.Next.RootPoint, ChainCode: cert.Next.ChainCode}, []uint32{0, index})
			if e != nil || a.Leaf != b.Leaf {
				t.Fatal("derived path changed", index, e)
			}
		}
		next.Status = "Active"
		current = next
		t.Logf("MAINTENANCE_PASS operation=%s epoch=%d members=%d required=%d", operation, current.Epoch, len(current.Members), current.RequiredSigners)
	}
	for _, v := range n.nodes {
		n.stop(v)
	}
	n.waitLocalMaintenance(t, final)
}
