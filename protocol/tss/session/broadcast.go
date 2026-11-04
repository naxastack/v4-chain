package session

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
)

type EchoRecorder interface {
	RecordEcho([32]byte, [32]byte, [32]byte) error
}
type broadcastKey struct {
	origin, phase uint16
	seq           uint32
}
type broadcastState struct {
	digest               [32]byte
	statement            *wire.Frame
	echoes               map[uint16]wire.Frame
	certified, delivered bool
}

// Broadcast is driven by a single worker owner. It does not own network tasks.
// Statements and echoes follow the fixed THORChain transcript-validation idea,
// but the all-participant certificate and naxa binding are local adaptations.
type Broadcast struct {
	m       manifest.Manifest
	hash    [32]byte
	local   uint16
	signer  wire.Signer
	journal EchoRecorder
	next    func() uint32
	states  map[broadcastKey]*broadcastState
	bytes   uint64
}

func NewBroadcast(m manifest.Manifest, local uint16, key wire.Signer, j EchoRecorder, next func() uint32) (*Broadcast, error) {
	if err := m.ValidateTransport(); err != nil {
		return nil, err
	}
	if _, ok := m.Route(local); !ok || key == nil || j == nil || next == nil {
		return nil, tss.ErrConfig
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	m, err = manifest.Decode(raw)
	if err != nil {
		return nil, err
	}
	h, err := m.Digest()
	if err != nil {
		return nil, err
	}
	return &Broadcast{m: m, hash: h, local: local, signer: key, journal: j, next: next, states: map[broadcastKey]*broadcastState{}}, nil
}
func (b *Broadcast) verify(f wire.Frame) error {
	if f.Header.NetworkID != b.m.NetworkID || f.Header.SessionID != b.m.SessionID || f.Header.ManifestHash != b.hash {
		return tss.ErrProtocol
	}
	member, ok := b.m.Route(f.Header.SenderSlot)
	if !ok {
		return tss.ErrAuth
	}
	return f.Verify(member.IdentityPublic)
}
func keyOf(f wire.Frame) broadcastKey {
	return broadcastKey{f.Header.SenderSlot, f.Header.Phase, f.Header.Sequence}
}
func (k broadcastKey) bytes() []byte {
	raw := make([]byte, 8)
	binary.BigEndian.PutUint16(raw, k.origin)
	binary.BigEndian.PutUint16(raw[2:], k.phase)
	binary.BigEndian.PutUint32(raw[4:], k.seq)
	return raw
}
func (b *Broadcast) journalKey(k broadcastKey) [32]byte {
	raw := append([]byte("naxa/tss/broadcast-key/v1"), b.m.SessionID[:]...)
	return sha256.Sum256(append(raw, k.bytes()...))
}
func (b *Broadcast) claim(n uint64) error {
	if b.bytes > b.m.Limits.IngressBytes || n > b.m.Limits.IngressBytes-b.bytes {
		return tss.ErrResource
	}
	b.bytes += n
	return nil
}
func (b *Broadcast) state(k broadcastKey, d [32]byte) (*broadcastState, error) {
	if _, ok := b.m.Route(k.origin); !ok || k.phase == 0 || k.seq == 0 {
		return nil, tss.ErrProtocol
	}
	if s := b.states[k]; s != nil {
		if s.digest != d {
			return nil, tss.ErrConflict
		}
		return s, nil
	}
	if len(b.states) >= int(b.m.Limits.SessionFrames) {
		return nil, tss.ErrResource
	}
	if err := b.claim(128); err != nil {
		return nil, err
	}
	s := &broadcastState{digest: d, echoes: map[uint16]wire.Frame{}}
	b.states[k] = s
	return s, nil
}
func cloneFrame(f wire.Frame) wire.Frame { f.Payload = append([]byte(nil), f.Payload...); return f }
func (b *Broadcast) OnStatement(f wire.Frame) (wire.Frame, error) {
	var empty wire.Frame
	if err := b.verify(f); err != nil {
		return empty, err
	}
	if f.Header.Kind != wire.Data || f.Header.RecipientSlot != 0 {
		return empty, tss.ErrProtocol
	}
	// The statement plus every signed echo must fit a complete certificate.
	projected := 4 + (4 + wire.MinFrameBytes + len(f.Payload)) + 2 + len(b.m.Participants)*(4+4+wire.MinFrameBytes+40)
	if projected > int(b.m.Limits.MaxFrameBytes)-wire.MinFrameBytes {
		return empty, tss.ErrResource
	}
	k, d := keyOf(f), f.Hash()
	s, err := b.state(k, d)
	if err != nil {
		return empty, err
	}
	if e, ok := s.echoes[b.local]; ok {
		return cloneFrame(e), nil
	}
	if err := b.journal.RecordEcho(b.m.SessionID, b.journalKey(k), d); err != nil {
		return empty, err
	}
	if s.statement == nil {
		if err := b.claim(uint64(wire.MinFrameBytes + len(f.Payload))); err != nil {
			return empty, err
		}
		copy := cloneFrame(f)
		s.statement = &copy
	}
	payload := append(k.bytes(), d[:]...)
	echo, err := wire.NewFrame(b.m, wire.Echo, b.local, 0, k.phase, b.next(), payload, b.signer)
	if err != nil {
		return empty, err
	}
	if err := b.claim(uint64(wire.MinFrameBytes + len(payload))); err != nil {
		return empty, err
	}
	s.echoes[b.local] = cloneFrame(echo)
	return echo, nil
}
func parseEcho(f wire.Frame) (broadcastKey, [32]byte, error) {
	var d [32]byte
	if f.Header.Kind != wire.Echo || f.Header.RecipientSlot != 0 || len(f.Payload) != 40 {
		return broadcastKey{}, d, tss.ErrProtocol
	}
	k := broadcastKey{binary.BigEndian.Uint16(f.Payload), binary.BigEndian.Uint16(f.Payload[2:]), binary.BigEndian.Uint32(f.Payload[4:])}
	copy(d[:], f.Payload[8:])
	if f.Header.Phase != k.phase {
		return k, d, tss.ErrProtocol
	}
	return k, d, nil
}
func (b *Broadcast) OnEcho(f wire.Frame) (*wire.Frame, error) {
	if err := b.verify(f); err != nil {
		return nil, err
	}
	k, d, err := parseEcho(f)
	if err != nil {
		return nil, err
	}
	s, err := b.state(k, d)
	if err != nil {
		return nil, err
	}
	if _, ok := s.echoes[f.Header.SenderSlot]; !ok {
		if err := b.claim(uint64(wire.MinFrameBytes + len(f.Payload))); err != nil {
			return nil, err
		}
		s.echoes[f.Header.SenderSlot] = cloneFrame(f)
	}
	if s.statement == nil || s.certified || len(s.echoes) != len(b.m.Participants) {
		return nil, nil
	}
	statement, err := s.statement.Bytes()
	if err != nil {
		return nil, err
	}
	payload := make([]byte, 4)
	binary.BigEndian.PutUint32(payload, uint32(len(statement)))
	payload = append(payload, statement...)
	payload = binary.BigEndian.AppendUint16(payload, uint16(len(s.echoes)))
	for _, role := range b.m.SortedParticipants() {
		e, ok := s.echoes[role.RouteSlot]
		if !ok {
			return nil, tss.ErrProtocol
		}
		raw, err := e.Bytes()
		if err != nil {
			return nil, err
		}
		payload = binary.BigEndian.AppendUint32(payload, uint32(len(raw)))
		payload = append(payload, raw...)
	}
	cert, err := wire.NewFrame(b.m, wire.Certificate, b.local, 0, k.phase, b.next(), payload, b.signer)
	if err != nil {
		return nil, err
	}
	s.certified = true
	return &cert, nil
}
func readEmbedded(raw []byte, at *int) (wire.Frame, error) {
	var f wire.Frame
	if *at > len(raw)-4 {
		return f, tss.ErrProtocol
	}
	n := binary.BigEndian.Uint32(raw[*at:])
	*at += 4
	if n > uint32(len(raw)-*at) || n > wire.MaxFrameBytes+4 {
		return f, tss.ErrProtocol
	}
	f, err := wire.DecodeProof(raw[*at : *at+int(n)])
	*at += int(n)
	return f, err
}
func (b *Broadcast) OnCertificate(f wire.Frame) (wire.Frame, bool, error) {
	var empty wire.Frame
	if err := b.verify(f); err != nil {
		return empty, false, err
	}
	if f.Header.Kind != wire.Certificate || f.Header.RecipientSlot != 0 {
		return empty, false, tss.ErrProtocol
	}
	at := 0
	statement, err := readEmbedded(f.Payload, &at)
	if err != nil {
		return empty, false, err
	}
	if err := b.verify(statement); err != nil {
		return empty, false, err
	}
	if statement.Header.Kind != wire.Data || statement.Header.RecipientSlot != 0 || statement.Header.Phase != f.Header.Phase {
		return empty, false, tss.ErrProtocol
	}
	k, d := keyOf(statement), statement.Hash()
	if at > len(f.Payload)-2 {
		return empty, false, tss.ErrProtocol
	}
	n := int(binary.BigEndian.Uint16(f.Payload[at:]))
	at += 2
	if n != len(b.m.Participants) {
		return empty, false, tss.ErrProtocol
	}
	proofs := make(map[uint16]wire.Frame, n)
	for _, role := range b.m.SortedParticipants() {
		e, err := readEmbedded(f.Payload, &at)
		if err != nil {
			return empty, false, err
		}
		if err := b.verify(e); err != nil {
			return empty, false, err
		}
		ek, ed, err := parseEcho(e)
		if err != nil || ek != k || ed != d || e.Header.SenderSlot != role.RouteSlot {
			return empty, false, tss.ErrProtocol
		}
		proofs[role.RouteSlot] = e
	}
	if at != len(f.Payload) {
		return empty, false, tss.ErrProtocol
	}
	s, err := b.state(k, d)
	if err != nil {
		return empty, false, err
	}
	if s.delivered {
		return cloneFrame(statement), false, nil
	}
	if err := b.journal.RecordEcho(b.m.SessionID, b.journalKey(k), d); err != nil {
		return empty, false, err
	}
	if s.statement == nil {
		if err := b.claim(uint64(wire.MinFrameBytes + len(statement.Payload))); err != nil {
			return empty, false, err
		}
		copy := cloneFrame(statement)
		s.statement = &copy
	}
	for slot, e := range proofs {
		if _, ok := s.echoes[slot]; !ok {
			if err := b.claim(uint64(wire.MinFrameBytes + len(e.Payload))); err != nil {
				return empty, false, err
			}
			s.echoes[slot] = cloneFrame(e)
		}
	}
	s.delivered, s.certified = true, true
	return cloneFrame(statement), true, nil
}
