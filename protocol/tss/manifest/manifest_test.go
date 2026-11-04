package manifest_test

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
)

func fixture(t testing.TB, n int) manifest.Manifest {
	t.Helper()
	m := manifest.Manifest{Version: 1, Operation: manifest.Probe, Attempt: 1, OldEpoch: 1, NextEpoch: 1, ProtocolVersion: "/naxa/tss/1.0.0", Limits: manifest.DefaultLimits()}
	m.NetworkID[0], m.SessionID[0] = 1, 2
	for i := 1; i <= n; i++ {
		seed := sha256.Sum256([]byte(fmt.Sprintf("public-test-identity-%d", i)))
		key := ed25519.NewKeyFromSeed(seed[:])
		pub := key.Public().(ed25519.PublicKey)
		k, err := crypto.UnmarshalEd25519PublicKey(pub)
		if err != nil {
			t.Fatal(err)
		}
		id, err := peer.IDFromPublicKey(k)
		if err != nil {
			t.Fatal(err)
		}
		member := manifest.Member{NodeID: fmt.Sprintf("N%d", i), Slot: uint16(i), PeerID: id.String(), Addresses: []string{fmt.Sprintf("/ip4/127.0.0.1/tcp/%d", 13000+i)}}
		copy(member.IdentityPublic[:], pub)
		m.Next.Members = append(m.Next.Members, member)
		m.Participants = append(m.Participants, manifest.RoleMember{RouteSlot: uint16(i), NodeID: member.NodeID, NextSlot: uint16(i), NewReceiver: true})
	}
	m.Next.RequiredSigners = 2
	return m
}
func TestMaintenanceContextBinding(t *testing.T) {
	m := fixture(t, 4)
	old := fixture(t, 3)
	m.Operation = manifest.Reshare
	m.Old = old.Next
	m.OldEpoch = 1
	m.NextEpoch = 3
	m.Next.RequiredSigners = 3
	m.RootPoint, _ = hex.DecodeString("0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798")
	m.ChainCode = bytes.Repeat([]byte{1}, 32)
	for i := 0; i < 3; i++ {
		m.Participants[i].OldDealer = true
		m.Participants[i].OldSlot = uint16(i + 1)
	}
	h, e := m.Digest()
	if e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*manifest.Manifest){func(v *manifest.Manifest) { v.Old.RequiredSigners = 3 }, func(v *manifest.Manifest) { v.Next.RequiredSigners = 2 }, func(v *manifest.Manifest) { v.OldEpoch = 2 }, func(v *manifest.Manifest) { v.RootPoint[0] = 3 }, func(v *manifest.Manifest) { v.ChainCode[0] = 2 }, func(v *manifest.Manifest) {
		v.Participants[2].OldDealer = false
		v.Participants[2].OldSlot = 0
		v.Participants[1].RouteSlot = 2
		v.Participants[2].RouteSlot = 3
	}} {
		copy := m
		copy.RootPoint = append([]byte(nil), m.RootPoint...)
		copy.ChainCode = append([]byte(nil), m.ChainCode...)
		copy.Participants = append([]manifest.RoleMember(nil), m.Participants...)
		change(&copy)
		got, e := copy.Digest()
		if e != nil {
			t.Fatal(e)
		}
		if got == h {
			t.Fatal("maintenance field not bound")
		}
	}
	bad := m
	bad.Participants = append([]manifest.RoleMember(nil), m.Participants...)
	bad.Participants[0].RouteSlot, bad.Participants[1].RouteSlot = 2, 1
	if bad.Validate() == nil {
		t.Fatal("arbitrary routing assignment accepted")
	}
}

func TestManifestNumericSlotsAndThresholds(t *testing.T) {
	for _, mutate := range []func(*manifest.Manifest){
		func(m *manifest.Manifest) { m.Next.Members[0].Slot = 0 },
		func(m *manifest.Manifest) { m.Next.Members[1].Slot = 1 },
		func(m *manifest.Manifest) { m.Next.RequiredSigners = 1 },
		func(m *manifest.Manifest) { m.Next.RequiredSigners = 4 },
		func(m *manifest.Manifest) { m.Next.Members[1].NodeID = m.Next.Members[0].NodeID },
		func(m *manifest.Manifest) { m.Next.Members[0].PeerID = m.Next.Members[1].PeerID },
		func(m *manifest.Manifest) { m.Participants[0].NewReceiver = false },
		func(m *manifest.Manifest) { m.Next.Members[0].Addresses[0] = "/dns4/example.invalid/tcp/1234" },
		func(m *manifest.Manifest) { m.Limits.MaxFrameBytes++ },
	} {
		m := fixture(t, 3)
		mutate(&m)
		if m.Validate() == nil {
			t.Fatal("invalid manifest accepted")
		}
	}
	m := fixture(t, 3)
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{11, 100} {
		m := fixture(t, n)
		if err := m.Validate(); err != nil {
			t.Fatal(err)
		}
		if m.ValidateRuntime() == nil {
			t.Fatal("unadmitted runtime capacity accepted")
		}
	}
}

func TestCanonicalManifestBindsOldAndNewCommittee(t *testing.T) {
	m := fixture(t, 3)
	original, err := m.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(original[:]) != "94cb79fa3582a6444dd6076454cf0ed33a9eea469942b456ac112cecc23d3d48" {
		t.Fatal("canonical golden changed")
	}
	for _, mutate := range []func(*manifest.Manifest){
		func(m *manifest.Manifest) { m.SessionID[1]++ },
		func(m *manifest.Manifest) { m.NetworkID[1]++ },
		func(m *manifest.Manifest) { m.Attempt++ },
		func(m *manifest.Manifest) { m.NextEpoch++ },
		func(m *manifest.Manifest) { m.Limits.IngressBytes-- },
		func(m *manifest.Manifest) { m.Next.Members[0].Addresses[0] = "/ip4/127.0.0.1/tcp/14001" },
		func(m *manifest.Manifest) {
			m.Old = m.Next
			m.Old.Members = append([]manifest.Member(nil), m.Next.Members...)
			for i := range m.Participants {
				m.Participants[i].OldSlot = uint16(i + 1)
				m.Participants[i].OldDealer = true
			}
		},
	} {
		changed := fixture(t, 3)
		mutate(&changed)
		d, err := changed.Digest()
		if err != nil {
			t.Fatal(err)
		}
		if d == original {
			t.Fatal("manifest field not bound")
		}
	}
	canonical, err := m.CanonicalBytes()
	if err != nil {
		t.Fatal(err)
	}
	// A fixed digest protects the byte contract independently of map/JSON order.
	t.Logf("canonical SHA256=%s bytes=%d", hex.EncodeToString(original[:]), len(canonical))
	if !bytes.Equal(canonical, mustCanonical(t, m)) {
		t.Fatal("unstable canonical encoding")
	}
}

func mustCanonical(t *testing.T, m manifest.Manifest) []byte {
	t.Helper()
	b, e := m.CanonicalBytes()
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func TestStrictManifestAndPartyID(t *testing.T) {
	if _, err := manifest.Decode([]byte(`{"Version":1,"Version":2}`)); err == nil {
		t.Fatal("duplicate JSON field accepted")
	}
	if _, err := manifest.Decode(bytes.Repeat([]byte("x"), 65537)); err == nil {
		t.Fatal("large manifest accepted")
	}
	id, err := manifest.SDKPartyID(10)
	if err != nil || id[31] != 10 {
		t.Fatalf("party id: %x %v", id, err)
	}
	if _, err := manifest.SDKPartyID(0); err == nil {
		t.Fatal("zero slot accepted")
	}
}
