// Package testkit provides deterministic public-test identities, never BTC keys.
// It is imported by tests only and is not used by the validation CLI.
package testkit

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net"
	"path/filepath"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
)

func Fixture(t testing.TB, n int) (manifest.Manifest, map[uint16]crypto.PrivKey) {
	t.Helper()
	m := manifest.Manifest{Version: 1, Operation: manifest.Probe, Attempt: 1, NextEpoch: 1, ProtocolVersion: "/naxa/tss/1.0.0", Limits: manifest.DefaultLimits()}
	m.NetworkID[0], m.SessionID[0] = 11, 22
	keys := map[uint16]crypto.PrivKey{}
	for i := 1; i <= n; i++ {
		seed := sha256.Sum256([]byte(fmt.Sprintf("test-only-key-%d", i)))
		key, pub, err := crypto.GenerateEd25519Key(bytes.NewReader(seed[:]))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := pub.Raw()
		if err != nil {
			t.Fatal(err)
		}
		id, err := peer.IDFromPublicKey(pub)
		if err != nil {
			t.Fatal(err)
		}
		member := manifest.Member{NodeID: fmt.Sprintf("N%03d", i), Slot: uint16(i), PeerID: id.String(), Addresses: []string{fmt.Sprintf("/ip4/127.0.0.1/tcp/%d", 14000+i)}}
		copy(member.IdentityPublic[:], raw)
		m.Next.Members = append(m.Next.Members, member)
		m.Participants = append(m.Participants, manifest.RoleMember{RouteSlot: uint16(i), NodeID: member.NodeID, NextSlot: uint16(i), NewReceiver: true})
		keys[uint16(i)] = key
	}
	m.Next.RequiredSigners = 2
	if err := m.ValidateRuntime(); err != nil {
		t.Fatal(err)
	}
	return m, keys
}

func LocalNodes(t testing.TB, n int) (manifest.Manifest, []string, []*store.Identity) {
	t.Helper()
	m, _ := Fixture(t, n)
	homes := make([]string, n)
	ids := make([]*store.Identity, n)
	listeners := make([]net.Listener, 0, n)
	defer func() {
		for _, l := range listeners {
			l.Close()
		}
	}()
	parent := t.TempDir()
	for i := range homes {
		homes[i] = filepath.Join(parent, fmt.Sprintf("node-%d", i))
		id, err := store.InitIdentity(homes[i])
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = id
		d := id.Descriptor()
		m.Next.Members[i].PeerID = d.PeerID
		m.Next.Members[i].IdentityPublic = d.IdentityPublic
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		listeners = append(listeners, l)
		port := l.Addr().(*net.TCPAddr).Port
		m.Next.Members[i].Addresses = []string{fmt.Sprintf("/ip4/127.0.0.1/tcp/%d", port)}
	}
	if err := m.ValidateRuntime(); err != nil {
		t.Fatal(err)
	}
	return m, homes, ids
}
