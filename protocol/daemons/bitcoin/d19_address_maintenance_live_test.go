package bitcoin_test

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func newD19AddressUser(t *testing.T, n *validatorNetwork, name string) *voteNode {
	t.Helper()
	user := &voteNode{home: filepath.Join(n.work, name)}
	raw := cli(t, n.bin, "keys", "add", "validator", "--keyring-backend", "test", "--home", user.home, "--output", "json")
	var key struct{ Address string }
	if e := json.Unmarshal(raw, &key); e != nil || key.Address == "" {
		t.Fatal("new isolated user", e)
	}
	user.owner = key.Address
	hash := n.broadcast(n.nodes[0], n.nodes[0], []string{"tx", "bank", "send", n.nodes[0].owner, user.owner, "1000000000000000000000adv4tnt"})
	eventually(t, 40*time.Second, func() bool { _, ok := n.committed(n.nodes[0], hash); return ok })
	return user
}

// Same public transport-role construction as the already accepted T01 fixture.
func d19MaintenanceRoles(old, next manifest.Committee) []manifest.RoleMember {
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
	for _, member := range next.Members {
		found := false
		for _, r := range roles {
			if r.NodeID == member.NodeID {
				found = true
			}
		}
		if !found {
			roles = append(roles, manifest.RoleMember{RouteSlot: uint16(len(roles) + 1), NodeID: member.NodeID, NextSlot: member.Slot, NewReceiver: true})
		}
	}
	return roles
}
func d19MaintenanceMember(p btc.TSSMember) manifest.Member {
	out := manifest.Member{NodeID: p.NodeId, Slot: uint16(p.Slot), PeerID: p.PeerId, DKGAuthPublic: p.DkgAuthPublic, Addresses: p.Addresses}
	copy(out.IdentityPublic[:], p.IdentityPublic)
	return out
}

func runD19AddressMaintenance(t *testing.T, n *validatorNetwork, current btc.TSSCommittee, initial dkg.ActivationCertificate, pendingUser *voteNode, pending btc.DepositAddressView, miner string) {
	t.Helper()
	var originals []btc.DepositAddressView
	for _, node := range n.nodes[:3] {
		var q btc.QueryDepositAddressResponse
		queryD15Proto(t, n, n.nodes[0], 0, &q, "deposit-address", node.owner)
		originals = append(originals, q.Address)
	}
	fresh := newD19AddressUser(t, n, "wait-during-maintenance")
	// Governance authority is already committed in the policy; reuse the same
	// standard module-account derivation rather than accepting an external signer.
	gov := d19GovAuthority(t, n.nodes[0].owner)
	root := initial.Root
	var newest btc.DepositAddressView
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
		next := btc.TSSCommittee{Version: current.Version + 1, WalletId: current.WalletId, BitcoinGenesis: current.BitcoinGenesis, Algorithm: current.Algorithm, RequiredSigners: spec.required, Epoch: current.Epoch + 1, RootId: bytes.Clone(root.RootID[:]), Status: "Candidate"}
		m := manifest.Manifest{Version: 1, NetworkID: initial.Manifest.NetworkID, Operation: spec.operation, Attempt: 1, OldEpoch: current.Epoch, NextEpoch: next.Epoch, RootPoint: root.RootPoint[:], ChainCode: root.ChainCode[:], ProtocolVersion: "/naxa/tss/1.0.0", Limits: manifest.DefaultLimits()}
		if _, e := rand.Read(m.SessionID[:]); e != nil {
			t.Fatal(e)
		}
		taskID := make([]byte, 32)
		if _, e := rand.Read(taskID); e != nil {
			t.Fatal(e)
		}
		for _, p := range current.Members {
			m.Old.Members = append(m.Old.Members, d19MaintenanceMember(p))
		}
		m.Old.RequiredSigners = uint16(current.RequiredSigners)
		for i, index := range spec.members {
			p := n.nodes[index].tssMember
			p.Slot = uint32(i + 1)
			next.Members = append(next.Members, p)
			m.Next.Members = append(m.Next.Members, d19MaintenanceMember(p))
		}
		m.Next.RequiredSigners = uint16(spec.required)
		m.Participants = d19MaintenanceRoles(m.Old, m.Next)
		if e := m.ValidateTransport(); e != nil {
			t.Fatal(e)
		}
		raw, e := json.Marshal(m)
		if e != nil {
			t.Fatal(e)
		}
		operation := "Reshare"
		if spec.operation == manifest.Refresh {
			operation = "Refresh"
		}
		task := btc.TSSCeremony{TaskId: taskID, Attempt: 1, SessionId: m.SessionID[:], WalletId: current.WalletId, Operation: operation, OldVersion: current.Version, Next: &next, Manifest: raw, ValidFromHeight: 1, ValidUntilHeight: 10000}
		proposal := map[string]any{"messages": []json.RawMessage{d19GovernanceMessage(t, &btc.MsgProposeTSSConfig{Authority: gov, Committee: &next, ExpectedVersion: current.Version}), d19GovernanceMessage(t, &btc.MsgAuthorizeTSSCeremony{Authority: gov, Task: &task})}, "metadata": "", "deposit": "1adv4tnt", "title": fmt.Sprintf("D19 address maintenance %d", step), "summary": "Keep permanent addresses across real maintenance", "expedited": false}
		path := filepath.Join(n.work, fmt.Sprintf("address-maintenance-%d.json", step))
		fixtureJSON(t, path, proposal)
		sendGov := func(node *voteNode, args ...string) {
			hash := n.broadcast(n.nodes[0], node, args)
			eventually(t, 40*time.Second, func() bool { _, ok := n.committed(n.nodes[0], hash); return ok })
		}
		sendGov(n.nodes[0], "tx", "gov", "submit-proposal", path)
		for _, node := range n.nodes {
			sendGov(node, "tx", "gov", "vote", fmt.Sprint(step+3), "yes")
		}
		var certRaw []byte
		eventually(t, 60*time.Second, func() bool {
			certRaw = nil
			for _, p := range m.Participants {
				var node *voteNode
				for _, v := range n.nodes {
					if v.tssMember.NodeId == p.NodeID {
						node = v
					}
				}
				if node == nil {
					t.Fatal("participant missing")
				}
				raw, e := os.ReadFile(filepath.Join(node.home, "tss", "prepared-"+hex.EncodeToString(taskID)+".public"))
				if e != nil {
					return false
				}
				if certRaw == nil {
					certRaw = raw
				} else if !bytes.Equal(certRaw, raw) {
					t.Fatal("maintenance public certificates disagree")
				}
			}
			return len(certRaw) > 0
		})
		rejected := submitD15(t, n, fresh, "request-deposit-address")
		if rejected.Code == 0 {
			t.Fatal("new allocation accepted during authorized maintenance", rejected)
		}
		var missing btc.QueryDepositAddressResponse
		queryD15Proto(t, n, n.nodes[0], 0, &missing, "deposit-address", fresh.owner)
		if missing.Address.RequestId != 0 {
			t.Fatal("failed maintenance request allocated state", missing)
		}
		var cert maintenance.Certificate
		if e = maintenance.Decode(certRaw, &cert, maintenance.MaxCertificateBytes); e != nil {
			t.Fatal(e)
		}
		if _, e = cert.Canonical(); e != nil {
			t.Fatal(e)
		}
		if cert.Next.RootID != root.RootID || cert.Next.RootPoint != root.RootPoint || cert.Next.ChainCode != root.ChainCode {
			t.Fatal("maintenance changed wallet root")
		}
		requireD15Success(t, submitD15(t, n, n.nodes[0], "submit-tss-activation", hex.EncodeToString(taskID), hex.EncodeToString(certRaw)))
		eventually(t, 45*time.Second, func() bool {
			for _, member := range next.Members {
				var node *voteNode
				for _, v := range n.nodes {
					if v.tssMember.NodeId == member.NodeId {
						node = v
					}
				}
				keys, e := keystore.Open(filepath.Join(node.home, "tss"))
				if e != nil {
					return false
				}
				state, e := keys.CurrentStatus(cert.Next.RootID)
				closeErr := keys.Close()
				if e != nil || closeErr != nil {
					return false
				}
				at, e := state.History.Current()
				if e != nil || state.Blocked || at.Epoch != next.Epoch || at.RootPoint != root.RootPoint || at.ChainCode != root.ChainCode {
					return false
				}
			}
			return true
		})
		for i, node := range n.nodes[:3] {
			var q btc.QueryDepositAddressResponse
			queryD15Proto(t, n, n.nodes[0], 0, &q, "deposit-address", node.owner)
			a, b := q.Address, originals[i]
			if a.RegistrationId != b.RegistrationId || a.AllocationIndex != b.AllocationIndex || a.InitialKeyEpoch != b.InitialKeyEpoch || a.DerivationReference != b.DerivationReference || !bytes.Equal(a.Script, b.Script) || a.Status != "Registered" {
				t.Fatal("maintenance changed permanent binding", a, b)
			}
		}
		if step == 0 {
			requireD15Success(t, submitD15(t, n, n.nodes[0], "finalize-derived-deposit-address", strconv.FormatUint(pending.RequestId, 10), pendingUser.owner))
			var q btc.QueryDepositAddressResponse
			queryD15Proto(t, n, n.nodes[0], 0, &q, "deposit-address", pendingUser.owner)
			if q.Address.Status != "Registered" || q.Address.InitialKeyEpoch != 1 {
				t.Fatal("cross-epoch finalize changed initial epoch", q.Address)
			}
		}
		next.Status = "Active"
		current = next
		n.retain(fmt.Sprintf("address-maintenance-%d.public.json.txt", step), certRaw)
		t.Logf("D19_ADDRESS_MAINTENANCE_PASS operation=%s epoch=%d members=%d required=%d", operation, current.Epoch, len(current.Members), current.RequiredSigners)
	}
	requireD15Success(t, submitD15(t, n, fresh, "request-deposit-address"))
	var q btc.QueryDepositAddressResponse
	queryD15Proto(t, n, n.nodes[0], 0, &q, "deposit-address", fresh.owner)
	newest = q.Address
	if newest.Status != "Registered" || newest.InitialKeyEpoch != 6 {
		t.Fatal("new allocation did not use current epoch", newest)
	}
	entries := []registry.Entry{{Recipient: n.nodes[0].owner, Script: originals[0].Script}, {Recipient: fresh.owner, Script: newest.Script}}
	id := fundD19DerivedAmounts(t, n, entries, []int64{3000, 4000}, 12000)
	n.coreCall("generatetoaddress", "2", miner)
	evidence := exportD15ScanEvidence(t, n, n.nodes[0], id, nil, 113)
	submitD15Headers(t, n, evidence)
	evidence = exportD15ScanEvidence(t, n, n.nodes[0], id, []uint32{0, 1}, 113)
	bundle, e := buildD15Bundle(evidence, id, []uint32{0, 1})
	if e != nil {
		t.Fatal(e)
	}
	credited := submitD15(t, n, n.nodes[2], "deposit-btc", d15BundleFile(t, n, bundle))
	requireD15Success(t, credited)
	snapshot := queryD15Snapshot(t, n, credited.Height, id, []uint32{0, 1})
	if snapshot.Supply != 24000 || snapshot.Balances[n.nodes[0].owner] != 13000 || snapshot.Balances[n.nodes[1].owner] != 5000 || snapshot.Balances[n.nodes[2].owner] != 2000 {
		t.Fatal("old address payment after maintenance failed", snapshot)
	}
	raw := cli(t, n.bin, "query", "bank", "balances", fresh.owner, "--node", "tcp://127.0.0.1:"+n.nodes[0].rpc, "--output", "json")
	var coins struct {
		Balances []struct{ Denom, Amount string }
	}
	if e = json.Unmarshal(raw, &coins); e != nil {
		t.Fatal(e)
	}
	found := false
	for _, coin := range coins.Balances {
		if coin.Denom == "naxabtc" && coin.Amount == "4000" {
			found = true
		}
	}
	if !found {
		t.Fatal("new epoch address bank credit missing", string(raw))
	}
	n.retain("maintenance-bank-new-user.json.txt", raw)
	raw, _ = json.Marshal(snapshot)
	n.retain("maintenance-bank-snapshot.json.txt", raw)
	t.Logf("D19_MAINTENANCE_DEPOSIT_PASS old_epoch=1 new_epoch=6 old_user_total=13000 new_user_total=4000 supply=24000 txid=%s", id)
}

func d19GovAuthority(t *testing.T, owner string) string {
	t.Helper()
	prefix := strings.SplitN(owner, "1", 2)[0]
	a, e := bech32.ConvertAndEncode(prefix, authtypes.NewModuleAddress("gov"))
	if e != nil {
		t.Fatal(e)
	}
	return a
}
