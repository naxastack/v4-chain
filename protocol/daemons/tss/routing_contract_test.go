package tss

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"path/filepath"
	"testing"
)

func TestMaintenanceFixtureUsesCanonicalRejoinRoutes(t *testing.T) {
	var members []manifest.Member
	for i, name := range []string{"A", "B", "C", "D"} {
		p, e := InitNode(filepath.Join(t.TempDir(), name), "routing-test", bytes.Repeat([]byte{1}, 32), name, uint32(i+1), fmt.Sprintf("/ip4/127.0.0.1/tcp/%d", 24000+i))
		if e != nil {
			t.Fatal(e)
		}
		v := manifest.Member{NodeID: p.NodeId, Slot: uint16(p.Slot), PeerID: p.PeerId, DKGAuthPublic: p.DkgAuthPublic, Addresses: p.Addresses}
		copy(v.IdentityPublic[:], p.IdentityPublic)
		members = append(members, v)
	}
	point, _ := hex.DecodeString("0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798")
	m := manifest.Manifest{Version: 1, NetworkID: [32]byte{1}, SessionID: [32]byte{1}, Operation: manifest.Reshare, Attempt: 1, OldEpoch: 4, NextEpoch: 5, RootPoint: point, ChainCode: bytes.Repeat([]byte{1}, 32), ProtocolVersion: "/naxa/tss/1.0.0", Limits: manifest.DefaultLimits()}
	m.Old = manifest.Committee{Members: []manifest.Member{members[0], members[1], members[3]}, RequiredSigners: 2}
	m.Old.Members[2].Slot = 3
	m.Next = manifest.Committee{Members: members, RequiredSigners: 3}
	m.Participants = maintenanceRoles(m.Old, m.Next)
	if e := m.ValidateTransport(); e != nil {
		t.Fatal("fixture violates native canonical routing contract", e)
	}
	if m.Participants[2].NodeID != "D" || m.Participants[2].RouteSlot != 3 || m.Participants[2].NextSlot != 4 || m.Participants[3].NodeID != "C" || m.Participants[3].RouteSlot != 4 || m.Participants[3].OldDealer {
		t.Fatal("routing slots confused with share slots")
	}
}
