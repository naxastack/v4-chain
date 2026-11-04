package wire

import (
	"encoding/binary"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
)

// DecodeProof only parses a bounded embedded frame. Callers MUST verify its
// original signer and full manifest context; an outer signature is insufficient.
func DecodeProof(raw []byte) (Frame, error) {
	var f Frame
	if len(raw) < 4+MinFrameBytes || len(raw) > 4+MaxFrameBytes {
		return f, tss.ErrProtocol
	}
	if int(binary.BigEndian.Uint32(raw)) != len(raw)-4 {
		return f, tss.ErrProtocol
	}
	h, err := parseHeader(raw[4 : 4+HeaderBytes])
	if err != nil {
		return f, err
	}
	if int(h.PayloadLength) != len(raw)-4-MinFrameBytes {
		return f, tss.ErrProtocol
	}
	f.Header = h
	f.Payload = append([]byte(nil), raw[4+HeaderBytes:len(raw)-SignatureBytes]...)
	copy(f.Signature[:], raw[len(raw)-SignatureBytes:])
	return f, nil
}
