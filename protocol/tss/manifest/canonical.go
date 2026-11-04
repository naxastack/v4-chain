package manifest

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
)

func (m Manifest) CanonicalBytes() ([]byte, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	u8 := func(v uint8) { out.WriteByte(v) }
	u16 := func(v uint16) { _ = binary.Write(&out, binary.BigEndian, v) }
	u32 := func(v uint32) { _ = binary.Write(&out, binary.BigEndian, v) }
	u64 := func(v uint64) { _ = binary.Write(&out, binary.BigEndian, v) }
	b := func(v []byte) { u32(uint32(len(v))); out.Write(v) }
	s := func(v string) { b([]byte(v)) }
	c := func(c Committee) {
		members := append([]Member(nil), c.Members...)
		sort.Slice(members, func(i, j int) bool { return members[i].Slot < members[j].Slot })
		u16(c.RequiredSigners)
		u16(uint16(len(members)))
		for _, p := range members {
			s(p.NodeID)
			u16(p.Slot)
			s(p.PeerID)
			out.Write(p.IdentityPublic[:])
			b(p.DKGAuthPublic)
			u16(uint16(len(p.Addresses)))
			for _, a := range p.Addresses {
				s(a)
			}
		}
	}
	u16(m.Version)
	out.Write(m.NetworkID[:])
	out.Write(m.SessionID[:])
	u8(uint8(m.Operation))
	u64(m.Attempt)
	c(m.Old)
	c(m.Next)
	u64(m.OldEpoch)
	u64(m.NextEpoch)
	b(m.RootPoint)
	b(m.ChainCode)
	r := m.SortedParticipants()
	u16(uint16(len(r)))
	for _, p := range r {
		u16(p.RouteSlot)
		s(p.NodeID)
		u16(p.OldSlot)
		u16(p.NextSlot)
		var flags uint8
		if p.OldDealer {
			flags |= 1
		}
		if p.NewReceiver {
			flags |= 2
		}
		u8(flags)
	}
	u16(uint16(len(m.Signers)))
	for _, v := range m.Signers {
		u16(v)
	}
	u16(uint16(len(m.Path)))
	for _, v := range m.Path {
		u32(v)
	}
	b(m.MessageDigest)
	// Preserve historical non-signing certificates; bare-digest signing is rejected.
	if m.Operation == Sign {
		b(m.Payment)
	}
	s(m.ProtocolVersion)
	l := m.Limits
	u32(l.MaxFrameBytes)
	u16(l.Inbox)
	u64(l.IngressBytes)
	u64(l.EgressBytes)
	u32(l.PeerFrames)
	u32(l.SessionFrames)
	u64(l.JournalBytes)
	u32(l.JournalRecords)
	u32(l.DialMS)
	u32(l.IOMS)
	u32(l.ProbeMS)
	u32(l.CloseMS)
	if out.Len() > MaxManifestBytes {
		return nil, tss.ErrResource
	}
	return out.Bytes(), nil
}
func (m Manifest) Digest() ([32]byte, error) {
	b, err := m.CanonicalBytes()
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(append([]byte("naxa/tss/manifest/v1"), b...)), nil
}

// Decode rejects unknown, duplicate (including case aliases), trailing and deep JSON.
func Decode(raw []byte) (Manifest, error) {
	var m Manifest
	if len(raw) > MaxManifestBytes {
		return m, tss.ErrResource
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var walk func(int) error
	count := 0
	walk = func(depth int) error {
		count++
		if depth > 16 || count > 12000 {
			return tss.ErrResource
		}
		t, err := d.Token()
		if err != nil {
			return err
		}
		if delim, ok := t.(json.Delim); ok {
			switch delim {
			case '{':
				seen := map[string]bool{}
				for d.More() {
					k, err := d.Token()
					if err != nil {
						return err
					}
					key, ok := k.(string)
					if !ok {
						return tss.ErrConfig
					}
					key = strings.ToLower(key)
					if seen[key] {
						return tss.ErrConfig
					}
					seen[key] = true
					if err := walk(depth + 1); err != nil {
						return err
					}
				}
				end, err := d.Token()
				if err != nil || end != json.Delim('}') {
					return tss.ErrConfig
				}
			case '[':
				for d.More() {
					if err := walk(depth + 1); err != nil {
						return err
					}
				}
				end, err := d.Token()
				if err != nil || end != json.Delim(']') {
					return tss.ErrConfig
				}
			default:
				return tss.ErrConfig
			}
		}
		return nil
	}
	if err := walk(0); err != nil {
		return m, fmt.Errorf("%w: JSON structure", tss.ErrConfig)
	}
	if _, err := d.Token(); err != io.EOF {
		return m, tss.ErrConfig
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&m); err != nil {
		return m, fmt.Errorf("%w: manifest JSON", tss.ErrConfig)
	}
	return m, m.Validate()
}
