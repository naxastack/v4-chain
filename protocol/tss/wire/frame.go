// Package wire implements the versioned, signed and allocation-bounded TSS envelope.
package wire

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
)

const HeaderBytes = 118
const SignatureBytes = 64
const MinFrameBytes = HeaderBytes + SignatureBytes
const MaxFrameBytes = 65536

type Kind uint8

const (
	Data Kind = iota + 1
	Echo
	Certificate
	Ack
	Abort
)

type Header struct {
	Version                            uint16
	Kind                               Kind
	Flags                              uint8
	NetworkID, SessionID, ManifestHash [32]byte
	SenderSlot, RecipientSlot, Phase   uint16
	Sequence, PayloadLength            uint32
}
type Frame struct {
	Header    Header
	Payload   []byte
	Signature [64]byte
}
type Signer interface{ Sign([]byte) ([]byte, error) }
type Permit interface {
	PublicKey() [32]byte
	Recheck() error
}
type Guard interface {
	Reserve(string, Header, uint32) (Permit, error)
}

func (h Header) Validate() error {
	if h.Version != 1 || h.Kind < Data || h.Kind > Abort || h.Flags != 0 || h.SenderSlot == 0 || h.Phase == 0 || h.Sequence == 0 || h.PayloadLength > MaxFrameBytes-MinFrameBytes {
		return tss.ErrProtocol
	}
	if (h.Kind == Echo || h.Kind == Certificate) && h.RecipientSlot != 0 {
		return tss.ErrProtocol
	}
	if h.Kind == Ack && h.RecipientSlot == 0 {
		return tss.ErrProtocol
	}
	return nil
}
func (h Header) Bytes() []byte {
	b := make([]byte, HeaderBytes)
	copy(b, "NTSS")
	binary.BigEndian.PutUint16(b[4:], h.Version)
	b[6], b[7] = byte(h.Kind), h.Flags
	copy(b[8:40], h.NetworkID[:])
	copy(b[40:72], h.SessionID[:])
	copy(b[72:104], h.ManifestHash[:])
	binary.BigEndian.PutUint16(b[104:], h.SenderSlot)
	binary.BigEndian.PutUint16(b[106:], h.RecipientSlot)
	binary.BigEndian.PutUint16(b[108:], h.Phase)
	binary.BigEndian.PutUint32(b[110:], h.Sequence)
	binary.BigEndian.PutUint32(b[114:], h.PayloadLength)
	return b
}
func parseHeader(b []byte) (Header, error) {
	var h Header
	if len(b) != HeaderBytes || string(b[:4]) != "NTSS" {
		return h, tss.ErrProtocol
	}
	h.Version = binary.BigEndian.Uint16(b[4:])
	h.Kind = Kind(b[6])
	h.Flags = b[7]
	copy(h.NetworkID[:], b[8:40])
	copy(h.SessionID[:], b[40:72])
	copy(h.ManifestHash[:], b[72:104])
	h.SenderSlot = binary.BigEndian.Uint16(b[104:])
	h.RecipientSlot = binary.BigEndian.Uint16(b[106:])
	h.Phase = binary.BigEndian.Uint16(b[108:])
	h.Sequence = binary.BigEndian.Uint32(b[110:])
	h.PayloadLength = binary.BigEndian.Uint32(b[114:])
	return h, h.Validate()
}
func (f Frame) signingBytes() []byte {
	b := make([]byte, 0, 17+HeaderBytes+len(f.Payload))
	b = append(b, "naxa/tss/frame/v1"...)
	b = append(b, f.Header.Bytes()...)
	return append(b, f.Payload...)
}
func (f Frame) Hash() [32]byte {
	b := f.signingBytes()
	b = append(b, f.Signature[:]...)
	return sha256.Sum256(b)
}
func (f Frame) Verify(pub [32]byte) error {
	if err := f.Header.Validate(); err != nil {
		return err
	}
	if int(f.Header.PayloadLength) != len(f.Payload) {
		return tss.ErrProtocol
	}
	if !ed25519.Verify(pub[:], f.signingBytes(), f.Signature[:]) {
		return tss.ErrAuth
	}
	return nil
}
func NewFrame(m manifest.Manifest, kind Kind, sender, recipient, phase uint16, seq uint32, payload []byte, key Signer) (Frame, error) {
	var f Frame
	if len(payload) > MaxFrameBytes-MinFrameBytes {
		return f, tss.ErrResource
	}
	hash, err := m.Digest()
	if err != nil {
		return f, err
	}
	f.Header = Header{Version: 1, Kind: kind, NetworkID: m.NetworkID, SessionID: m.SessionID, ManifestHash: hash, SenderSlot: sender, RecipientSlot: recipient, Phase: phase, Sequence: seq, PayloadLength: uint32(len(payload))}
	if err := f.Header.Validate(); err != nil {
		return f, err
	}
	if _, ok := m.Route(sender); !ok {
		return f, tss.ErrConfig
	}
	if recipient != 0 {
		if _, ok := m.Route(recipient); !ok {
			return f, tss.ErrConfig
		}
	}
	f.Payload = append([]byte(nil), payload...)
	sig, err := key.Sign(f.signingBytes())
	if err != nil || len(sig) != 64 {
		return f, errors.Join(tss.ErrAuth, err)
	}
	copy(f.Signature[:], sig)
	return f, nil
}
func (f Frame) Bytes() ([]byte, error) {
	if err := f.Header.Validate(); err != nil {
		return nil, err
	}
	if len(f.Payload) != int(f.Header.PayloadLength) {
		return nil, tss.ErrProtocol
	}
	b := make([]byte, 4, 4+MinFrameBytes+len(f.Payload))
	binary.BigEndian.PutUint32(b, uint32(MinFrameBytes+len(f.Payload)))
	b = append(b, f.Header.Bytes()...)
	b = append(b, f.Payload...)
	b = append(b, f.Signature[:]...)
	return b, nil
}
func ReadFrame(ctx context.Context, r io.Reader, peer string, guard Guard) (Frame, error) {
	var f Frame
	var size [4]byte
	var header [HeaderBytes]byte
	if err := ctx.Err(); err != nil {
		return f, err
	}
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return f, err
	}
	n := binary.BigEndian.Uint32(size[:])
	if n < MinFrameBytes || n > MaxFrameBytes {
		return f, tss.ErrResource
	}
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return f, err
	}
	h, err := parseHeader(header[:])
	if err != nil {
		return f, err
	}
	if h.PayloadLength != n-MinFrameBytes {
		return f, tss.ErrProtocol
	}
	permit, err := guard.Reserve(peer, h, n)
	if err != nil {
		return f, err
	}
	if err := ctx.Err(); err != nil {
		return f, err
	}
	body := make([]byte, int(h.PayloadLength)+SignatureBytes)
	if _, err := io.ReadFull(r, body); err != nil {
		return f, err
	}
	if err := ctx.Err(); err != nil {
		return f, err
	}
	if err := permit.Recheck(); err != nil {
		return f, err
	}
	f.Header = h
	f.Payload = body[:h.PayloadLength]
	copy(f.Signature[:], body[h.PayloadLength:])
	return f, f.Verify(permit.PublicKey())
}
