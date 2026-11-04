// Package taurus adapts the controlled SDK without NAXA or process orchestration.
package taurus

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
	"github.com/taurusgroup/multi-party-sig/protocols/frost/keygen"
	"io"
)

const MaxEnvelopeBytes = 8192
const MaxDataBytes = 4096

// Codec freezes public context. Handler ownership and lifetime belong to the
// calling worker; the codec never owns a goroutine or gathers private configs.
type Codec struct {
	m     manifest.Manifest
	local uint16
	desc  frost.SessionDescriptor
}

func NewSession(m manifest.Manifest, local uint16) (*protocol.MultiHandler, *Codec, error) {
	if m.Operation != manifest.DKG {
		return nil, nil, tss.ErrOperationNotImplemented
	}
	if e := m.ValidateRuntime(); e != nil {
		return nil, nil, e
	}
	raw, e := json.Marshal(m)
	if e != nil {
		return nil, nil, tss.ErrConfig
	}
	m, e = manifest.Decode(raw)
	if e != nil {
		return nil, nil, e
	}
	member, ok := m.Route(local)
	if !ok {
		return nil, nil, tss.ErrConfig
	}
	ids := make([]party.ID, 0, len(m.Next.Members))
	var self party.ID
	for slot := uint16(1); int(slot) <= len(m.Next.Members); slot++ {
		id, e := manifest.SDKPartyID(slot)
		if e != nil {
			return nil, nil, e
		}
		ids = append(ids, party.ID(string(id[:])))
		if slot == member.Slot {
			self = party.ID(string(id[:]))
		}
	}
	digest, e := m.Digest()
	if e != nil {
		return nil, nil, e
	}
	var input bytes.Buffer
	input.WriteString("naxa/tss/dkg/start/v1")
	input.Write(m.NetworkID[:])
	input.Write(m.SessionID[:])
	input.Write(digest[:])
	bound := sha256.Sum256(input.Bytes())
	h, d, e := frost.NewKeygenSession(self, ids, int(m.Next.RequiredSigners)-1, bound[:])
	if e != nil {
		return nil, nil, tss.ErrProtocol
	}
	return h, &Codec{m: m, local: local, desc: d}, nil
}
func (c *Codec) check(m *protocol.Message, origin, recipient uint16) error {
	if m == nil || m.Protocol != c.desc.Protocol || !bytes.Equal(m.SSID, c.desc.SSID) || len(m.SSID) > 64 || m.RoundNumber < 2 || m.RoundNumber > 3 || len(m.Data) == 0 || len(m.Data) > MaxDataBytes {
		return tss.ErrProtocol
	}
	from, ok := c.m.Route(origin)
	if !ok {
		return tss.ErrAuth
	}
	id, e := manifest.SDKPartyID(from.Slot)
	if e != nil || !bytes.Equal([]byte(m.From), id[:]) {
		return tss.ErrAuth
	}
	if recipient == 0 {
		if m.To != "" || !m.Broadcast {
			return tss.ErrAuth
		}
	} else {
		to, ok := c.m.Route(recipient)
		if !ok || recipient != c.local && origin != c.local {
			return tss.ErrAuth
		}
		id, e := manifest.SDKPartyID(to.Slot)
		if e != nil || !bytes.Equal([]byte(m.To), id[:]) || m.Broadcast || m.RoundNumber != 3 {
			return tss.ErrAuth
		}
	}
	if m.RoundNumber == 2 && m.BroadcastVerification != nil || m.RoundNumber == 3 && len(m.BroadcastVerification) != 64 {
		return tss.ErrProtocol
	}
	if c.m.Operation == manifest.Sign {
		if !m.Broadcast || recipient != 0 || validateSignData(uint16(m.RoundNumber), m.Data) != nil {
			return tss.ErrProtocol
		}
	} else if c.m.Operation == manifest.Refresh {
		if _, e := keygen.ValidateRefreshData(uint16(m.RoundNumber), m.Broadcast, m.Data, int(c.m.Next.RequiredSigners)-1); e != nil {
			return tss.ErrProtocol
		}
	} else {
		if _, e := keygen.ValidateDKGData(uint16(m.RoundNumber), m.Broadcast, m.Data, int(c.m.Next.RequiredSigners)-1); e != nil {
			return tss.ErrProtocol
		}
	}
	return nil
}
func put16(b *bytes.Buffer, n int) { _ = binary.Write(b, binary.BigEndian, uint16(n)) }
func (c *Codec) Encode(m *protocol.Message) ([]byte, error) {
	recipient := uint16(0)
	if m != nil && m.To != "" {
		for _, v := range c.m.Next.Members {
			id, _ := manifest.SDKPartyID(v.Slot)
			if bytes.Equal([]byte(m.To), id[:]) {
				slot, ok := c.m.Slot(v.NodeID)
				if ok {
					recipient = slot
				}
				break
			}
		}
		if recipient == 0 {
			return nil, tss.ErrAuth
		}
	}
	if e := c.check(m, c.local, recipient); e != nil {
		return nil, e
	}
	var b bytes.Buffer
	put16(&b, 1)
	put16(&b, len(m.SSID))
	b.Write(m.SSID)
	b.Write([]byte(m.From))
	if m.To == "" {
		b.WriteByte(0)
	} else {
		b.WriteByte(1)
		b.Write([]byte(m.To))
	}
	put16(&b, len(m.Protocol))
	b.WriteString(m.Protocol)
	put16(&b, int(m.RoundNumber))
	if m.Broadcast {
		b.WriteByte(1)
	} else {
		b.WriteByte(0)
	}
	put16(&b, len(m.BroadcastVerification))
	b.Write(m.BroadcastVerification)
	_ = binary.Write(&b, binary.BigEndian, uint32(len(m.Data)))
	b.Write(m.Data)
	if b.Len() > MaxEnvelopeBytes {
		return nil, tss.ErrResource
	}
	return b.Bytes(), nil
}
func take(r *bytes.Reader, n, max int) ([]byte, error) {
	if n < 0 || n > max || n > r.Len() {
		return nil, tss.ErrProtocol
	}
	v := make([]byte, n)
	_, e := io.ReadFull(r, v)
	if e != nil {
		return nil, tss.ErrProtocol
	}
	return v, nil
}
func read16(r *bytes.Reader) (uint16, error) {
	var v uint16
	e := binary.Read(r, binary.BigEndian, &v)
	return v, e
}
func sized(r *bytes.Reader, max int) ([]byte, error) {
	n, e := read16(r)
	if e != nil {
		return nil, tss.ErrProtocol
	}
	return take(r, int(n), max)
}
func (c *Codec) Decode(raw []byte, origin, recipient uint16) (*protocol.Message, error) {
	if len(raw) == 0 || len(raw) > MaxEnvelopeBytes {
		return nil, tss.ErrResource
	}
	r := bytes.NewReader(raw)
	v, e := read16(r)
	if e != nil || v != 1 {
		return nil, tss.ErrProtocol
	}
	ssid, e := sized(r, 64)
	if e != nil {
		return nil, e
	}
	from, e := take(r, 32, 32)
	if e != nil {
		return nil, e
	}
	flag, e := r.ReadByte()
	if e != nil || flag > 1 {
		return nil, tss.ErrProtocol
	}
	var to []byte
	if flag == 1 {
		to, e = take(r, 32, 32)
		if e != nil {
			return nil, e
		}
	}
	p, e := sized(r, 64)
	if e != nil {
		return nil, e
	}
	number, e := read16(r)
	if e != nil || number < 2 || number > 3 {
		return nil, tss.ErrProtocol
	}
	b, e := r.ReadByte()
	if e != nil || b > 1 {
		return nil, tss.ErrProtocol
	}
	verification, e := sized(r, 64)
	if e != nil {
		return nil, e
	}
	// The fixed SDK hashes nil and an allocated empty verification slice
	// differently. Round-2 native output is nil; preserve that exact contract.
	if len(verification) == 0 {
		verification = nil
	}
	var n uint32
	if binary.Read(r, binary.BigEndian, &n) != nil || n > MaxDataBytes {
		return nil, tss.ErrProtocol
	}
	data, e := take(r, int(n), MaxDataBytes)
	if e != nil || r.Len() != 0 {
		return nil, tss.ErrProtocol
	}
	m := &protocol.Message{SSID: ssid, From: party.ID(string(from)), To: party.ID(string(to)), Protocol: string(p), RoundNumber: 0, Data: data, Broadcast: b == 1, BroadcastVerification: verification}
	// Untyped constants assign to the SDK's named round type without importing
	// its internal package. All other round values were rejected before this.
	m.RoundNumber = 2
	if number == 3 {
		m.RoundNumber = 3
	}
	if recipient != 0 && recipient != c.local {
		return nil, tss.ErrAuth
	}
	if e := c.check(m, origin, recipient); e != nil {
		return nil, e
	}
	return m, nil
}
