// Package manifest defines bounded public ceremony configuration, not chain authorization.
package manifest

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
)

type Operation uint8

const (
	Probe Operation = iota + 1
	DKG
	Sign
	Refresh
	Reshare
)
const MaxManifestBytes = 65536

type Limits struct {
	MaxFrameBytes                  uint32
	Inbox                          uint16
	IngressBytes, EgressBytes      uint64
	PeerFrames, SessionFrames      uint32
	JournalBytes                   uint64
	JournalRecords                 uint32
	DialMS, IOMS, ProbeMS, CloseMS uint32
}

func DefaultLimits() Limits {
	return Limits{65536, 32, 8 << 20, 8 << 20, 1024, 4096, 4 << 20, 4096, 5000, 5000, 30000, 5000}
}
func (l Limits) Validate() error {
	d := DefaultLimits()
	if l.MaxFrameBytes < 182 || l.MaxFrameBytes > d.MaxFrameBytes || l.Inbox == 0 || l.Inbox > d.Inbox || l.IngressBytes == 0 || l.IngressBytes > d.IngressBytes || l.EgressBytes == 0 || l.EgressBytes > d.EgressBytes || l.PeerFrames == 0 || l.PeerFrames > d.PeerFrames || l.SessionFrames == 0 || l.SessionFrames > d.SessionFrames || l.JournalBytes == 0 || l.JournalBytes > d.JournalBytes || l.JournalRecords == 0 || l.JournalRecords > d.JournalRecords {
		return fmt.Errorf("%w: limits", tss.ErrConfig)
	}
	for _, p := range [][2]uint32{{l.DialMS, d.DialMS}, {l.IOMS, d.IOMS}, {l.ProbeMS, 60000}, {l.CloseMS, d.CloseMS}} {
		if p[0] == 0 || p[0] > p[1] {
			return fmt.Errorf("%w: timeout", tss.ErrConfig)
		}
	}
	return nil
}

type Member struct {
	NodeID         string
	Slot           uint16
	PeerID         string
	IdentityPublic [32]byte
	DKGAuthPublic  []byte
	Addresses      []string
}
type Committee struct {
	Members         []Member
	RequiredSigners uint16
}
type RoleMember struct {
	RouteSlot              uint16
	NodeID                 string
	OldSlot, NextSlot      uint16
	OldDealer, NewReceiver bool
}
type Manifest struct {
	Version              uint16
	NetworkID, SessionID [32]byte
	Operation            Operation
	Attempt              uint64
	Old, Next            Committee
	OldEpoch, NextEpoch  uint64
	RootPoint, ChainCode []byte
	Participants         []RoleMember
	Signers              []uint16
	Path                 []uint32
	MessageDigest        []byte
	Payment              []byte
	ProtocolVersion      string
	Limits               Limits
}

func validNode(id string) bool {
	if len(id) < 1 || len(id) > 32 {
		return false
	}
	for _, c := range id {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

// ValidateAddress deliberately admits literal IPv4 loopback TCP only in D18.
func ValidateAddress(text string) error {
	a, err := ma.NewMultiaddr(text)
	if err != nil {
		return fmt.Errorf("%w: address", tss.ErrConfig)
	}
	p := a.Protocols()
	if len(p) != 2 || p[0].Code != ma.P_IP4 || p[1].Code != ma.P_TCP || a.String() != text {
		return fmt.Errorf("%w: address stack", tss.ErrConfig)
	}
	ip, _ := a.ValueForProtocol(ma.P_IP4)
	port, _ := a.ValueForProtocol(ma.P_TCP)
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || !net.ParseIP(ip).IsLoopback() {
		return fmt.Errorf("%w: address scope", tss.ErrConfig)
	}
	return nil
}

func validateCommittee(c Committee) (map[string]Member, error) {
	out := make(map[string]Member, len(c.Members))
	slots := map[uint16]bool{}
	peers := map[string]bool{}
	if len(c.Members) == 0 {
		if c.RequiredSigners != 0 {
			return nil, tss.ErrConfig
		}
		return out, nil
	}
	if len(c.Members) > 100 || c.RequiredSigners < 2 || int(c.RequiredSigners) > len(c.Members) {
		return nil, fmt.Errorf("%w: n/t", tss.ErrConfig)
	}
	for _, m := range c.Members {
		if !validNode(m.NodeID) || m.Slot == 0 || int(m.Slot) > len(c.Members) || slots[m.Slot] || peers[m.PeerID] {
			return nil, fmt.Errorf("%w: member identity/slot", tss.ErrConfig)
		}
		if _, ok := out[m.NodeID]; ok {
			return nil, tss.ErrConfig
		}
		key, err := crypto.UnmarshalEd25519PublicKey(m.IdentityPublic[:])
		if err != nil {
			return nil, tss.ErrConfig
		}
		id, err := peer.IDFromPublicKey(key)
		if err != nil || id.String() != m.PeerID {
			return nil, fmt.Errorf("%w: peer/public mismatch", tss.ErrConfig)
		}
		if len(m.DKGAuthPublic) != 0 {
			if len(m.DKGAuthPublic) != 33 {
				return nil, tss.ErrConfig
			}
			if _, err := crypto.UnmarshalSecp256k1PublicKey(m.DKGAuthPublic); err != nil {
				return nil, tss.ErrConfig
			}
		}
		if len(m.Addresses) != 1 || ValidateAddress(m.Addresses[0]) != nil {
			return nil, fmt.Errorf("%w: member address", tss.ErrConfig)
		}
		slots[m.Slot], peers[m.PeerID] = true, true
		out[m.NodeID] = m
	}
	return out, nil
}

func (m Manifest) Validate() error {
	if m.Operation == Probe && m.Limits.ProbeMS > 30000 {
		return fmt.Errorf("%w: probe deadline", tss.ErrConfig)
	}
	if m.Version != 1 || m.Operation < Probe || m.Operation > Reshare || m.NetworkID == ([32]byte{}) || m.SessionID == ([32]byte{}) || m.Attempt == 0 || m.NextEpoch == 0 || m.ProtocolVersion != tss.TransportProtocolID {
		return fmt.Errorf("%w: manifest context", tss.ErrConfig)
	}
	if err := m.Limits.Validate(); err != nil {
		return err
	}
	old, err := validateCommittee(m.Old)
	if err != nil {
		return err
	}
	next, err := validateCommittee(m.Next)
	if err != nil {
		return err
	}
	if len(next) == 0 || len(m.Participants) < 2 || len(m.Participants) > 100 {
		return tss.ErrConfig
	}
	identities := map[string]string{}
	authKeys := map[string]string{}
	for _, set := range []map[string]Member{old, next} {
		for node, member := range set {
			if previous, ok := identities[member.PeerID]; ok && previous != node {
				return tss.ErrConfig
			}
			identities[member.PeerID] = node
			if len(member.DKGAuthPublic) != 0 {
				key := string(member.DKGAuthPublic)
				if previous, ok := authKeys[key]; ok && previous != node {
					return tss.ErrConfig
				}
				authKeys[key] = node
			}
		}
	}
	for id, a := range old {
		if b, ok := next[id]; ok {
			if a.PeerID != b.PeerID || a.IdentityPublic != b.IdentityPublic || strings.Join(a.Addresses, "\x00") != strings.Join(b.Addresses, "\x00") {
				return fmt.Errorf("%w: identity rotation", tss.ErrConfig)
			}
		}
	}
	if m.Operation == DKG {
		if len(old) != 0 || len(m.RootPoint) != 0 || len(m.ChainCode) != 0 {
			return tss.ErrConfig
		}
	}
	if m.Operation == Sign || m.Operation == Refresh || m.Operation == Reshare {
		if len(old) == 0 || m.OldEpoch == 0 || len(m.RootPoint) != 33 || len(m.ChainCode) != 32 {
			return tss.ErrConfig
		}
		if _, err := crypto.UnmarshalSecp256k1PublicKey(m.RootPoint); err != nil {
			return tss.ErrConfig
		}
		if m.Operation != Sign && m.NextEpoch <= m.OldEpoch {
			return tss.ErrConfig
		}
	}
	if m.Operation == Probe && (len(m.RootPoint) != 0 || len(m.ChainCode) != 0 || len(m.Path) != 0 || len(m.MessageDigest) != 0 || len(m.Signers) != 0) {
		return fmt.Errorf("%w: probe contains cryptographic operation data", tss.ErrConfig)
	}
	if m.Operation == Sign {
		if len(m.Payment) == 0 || len(m.Payment) > 32768 || len(m.MessageDigest) != 32 || len(m.Path) == 0 || len(m.Signers) < int(m.Old.RequiredSigners) || len(m.Signers) != len(m.Participants) || m.NextEpoch != m.OldEpoch || len(old) != len(next) || m.Old.RequiredSigners != m.Next.RequiredSigners {
			return tss.ErrConfig
		}
		for node, a := range old {
			b, ok := next[node]
			if !ok || a.Slot != b.Slot || !bytes.Equal(a.DKGAuthPublic, b.DKGAuthPublic) {
				return tss.ErrConfig
			}
		}
		for _, r := range m.Participants {
			if !r.OldDealer || r.NewReceiver || r.NextSlot != 0 {
				return tss.ErrConfig
			}
		}
	}
	if (m.Operation != Sign && len(m.Payment) != 0) || len(m.Path) > 10 || len(m.MessageDigest) > 32 {
		return tss.ErrConfig
	}
	for _, p := range m.Path {
		if p >= 1<<31 {
			return tss.ErrConfig
		}
	}
	seen := map[string]bool{}
	routes := map[uint16]bool{}
	seenPeer := map[string]bool{}
	addresses := map[string]bool{}
	dealers := 0
	for _, r := range m.Participants {
		if seen[r.NodeID] || r.RouteSlot == 0 || int(r.RouteSlot) > len(m.Participants) || routes[r.RouteSlot] || (!r.OldDealer && !r.NewReceiver) {
			return tss.ErrConfig
		}
		a, aok := old[r.NodeID]
		b, bok := next[r.NodeID]
		if r.OldDealer {
			if !aok || r.OldSlot != a.Slot {
				return tss.ErrConfig
			}
			dealers++
		} else if r.OldSlot != 0 {
			return tss.ErrConfig
		}
		if r.NewReceiver {
			if !bok || r.NextSlot != b.Slot {
				return tss.ErrConfig
			}
		} else if r.NextSlot != 0 {
			return tss.ErrConfig
		}
		member := b
		if !bok {
			member = a
		}
		if seenPeer[member.PeerID] || addresses[member.Addresses[0]] {
			return fmt.Errorf("%w: duplicate routing identity/address", tss.ErrConfig)
		}
		seen[r.NodeID], routes[r.RouteSlot], seenPeer[member.PeerID], addresses[member.Addresses[0]] = true, true, true, true
	}
	for id := range next {
		if m.Operation == Sign {
			continue
		}
		if !seen[id] {
			return fmt.Errorf("%w: missing new receiver", tss.ErrConfig)
		}
		found := false
		for _, r := range m.Participants {
			if r.NodeID == id && r.NewReceiver {
				found = true
			}
		}
		if !found {
			return tss.ErrConfig
		}
	}
	if m.Operation == Reshare || m.Operation == Refresh {
		if dealers < int(m.Old.RequiredSigners) {
			return tss.ErrConfig
		}
	}
	if m.Operation == Refresh {
		if len(old) != len(next) || m.Old.RequiredSigners != m.Next.RequiredSigners {
			return tss.ErrConfig
		}
		for node, a := range old {
			b, ok := next[node]
			if !ok || a.Slot != b.Slot {
				return tss.ErrConfig
			}
		}
	}
	// Routing slots are uniquely derived: selected old dealers by old slot,
	// then all still-unlisted new receivers by next slot. Crypto slots remain separate.
	var ordered []string
	added := map[string]bool{}
	for slot := 1; slot <= len(m.Old.Members); slot++ {
		for _, r := range m.Participants {
			if r.OldDealer && int(r.OldSlot) == slot {
				ordered = append(ordered, r.NodeID)
				added[r.NodeID] = true
			}
		}
	}
	for slot := 1; slot <= len(m.Next.Members); slot++ {
		if m.Operation == Sign {
			break
		}
		for _, member := range m.Next.Members {
			if int(member.Slot) == slot && !added[member.NodeID] {
				ordered = append(ordered, member.NodeID)
				added[member.NodeID] = true
			}
		}
	}
	if len(ordered) != len(m.Participants) {
		return tss.ErrConfig
	}
	for i, node := range ordered {
		for _, r := range m.Participants {
			if r.NodeID == node && int(r.RouteSlot) != i+1 {
				return tss.ErrConfig
			}
		}
	}
	var last uint16
	for _, s := range m.Signers {
		if s <= last || int(s) > len(m.Old.Members) {
			return tss.ErrConfig
		}
		last = s
		found := false
		for _, r := range m.Participants {
			if r.OldDealer && r.OldSlot == s {
				found = true
			}
		}
		if !found {
			return tss.ErrConfig
		}
	}
	return nil
}

func (m Manifest) ValidateRuntime() error {
	if err := m.Validate(); err != nil {
		return err
	}
	if m.Operation != Probe && m.Operation != DKG {
		return tss.ErrOperationNotImplemented
	}
	if len(m.Participants) > 10 {
		return fmt.Errorf("%w: runtime capacity not admitted", tss.ErrConfig)
	}
	if m.Operation == DKG {
		if len(m.Participants) > 4 || m.OldEpoch != 0 || m.NextEpoch != 1 || len(m.Signers) != 0 || len(m.Path) != 0 || len(m.MessageDigest) != 0 {
			return fmt.Errorf("%w: initial DKG admission", tss.ErrConfig)
		}
		for _, p := range m.Next.Members {
			if len(p.DKGAuthPublic) != 33 {
				return fmt.Errorf("%w: DKG authentication point required", tss.ErrConfig)
			}
		}
	}
	return nil
}

// ValidateTransport admits only bounded public routing. It is not permission
// to execute a cryptographic operation; each worker validates its own operation.
func (m Manifest) ValidateTransport() error {
	if m.Operation == Probe || m.Operation == DKG {
		return m.ValidateRuntime()
	}
	if err := m.Validate(); err != nil {
		return err
	}
	if len(m.Old.Members) > 4 || len(m.Next.Members) > 4 || len(m.Participants) > 8 {
		return tss.ErrResource
	}
	if m.Operation != Sign && (m.OldEpoch == ^uint64(0) || m.NextEpoch != m.OldEpoch+1 || len(m.Signers) != 0 || len(m.Path) != 0 || len(m.MessageDigest) != 0) {
		return tss.ErrConfig
	}
	if m.Operation == Sign && len(m.Path) > 8 {
		return tss.ErrConfig
	}
	for _, c := range []Committee{m.Old, m.Next} {
		for _, member := range c.Members {
			if len(member.DKGAuthPublic) != 33 {
				return tss.ErrConfig
			}
		}
	}
	return nil
}

func (m Manifest) Route(slot uint16) (Member, bool) {
	for _, r := range m.Participants {
		if r.RouteSlot == slot {
			for _, c := range []Committee{m.Next, m.Old} {
				for _, p := range c.Members {
					if p.NodeID == r.NodeID {
						return p, true
					}
				}
			}
		}
	}
	return Member{}, false
}
func (m Manifest) Slot(node string) (uint16, bool) {
	for _, r := range m.Participants {
		if r.NodeID == node {
			return r.RouteSlot, true
		}
	}
	return 0, false
}
func (m Manifest) SortedParticipants() []RoleMember {
	r := append([]RoleMember(nil), m.Participants...)
	sort.Slice(r, func(i, j int) bool { return r[i].RouteSlot < r[j].RouteSlot })
	return r
}
func SDKPartyID(slot uint16) ([32]byte, error) {
	var id [32]byte
	if slot == 0 || slot > 100 {
		return id, tss.ErrConfig
	}
	binary.BigEndian.PutUint16(id[30:], slot)
	return id, nil
}

// SameIdentity is used before an owned local identity is attached to a session.
func (m Member) SameIdentity(id string, pub []byte) bool {
	return id == m.PeerID && bytes.Equal(pub, m.IdentityPublic[:])
}
