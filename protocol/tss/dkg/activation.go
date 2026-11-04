package dkg

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
)

const PreparedPhase uint16 = 100
const ActivationPhase uint16 = 101
const MaxCertificateBytes = 32768

// ActivationCertificate contains ORIGINAL participant signatures. A coordinator
// summary, threshold subset, or transport acknowledgement cannot activate a root.
type ActivationCertificate struct {
	Manifest manifest.Manifest
	Auth     []AuthDescriptor
	Root     PublicRoot
	Prepared []wire.Frame
}

func PreparePayload(r PublicRoot) ([]byte, error) {
	d, e := r.Digest()
	if e != nil {
		return nil, e
	}
	var b bytes.Buffer
	u16(&b, 1)
	b.Write(r.RootID[:])
	b.Write(d[:])
	return b.Bytes(), nil
}
func ValidatePrepared(m manifest.Manifest, r PublicRoot, f wire.Frame) error {
	d, e := m.Digest()
	if e != nil {
		return e
	}
	if r.NetworkID != m.NetworkID || r.OriginSession != m.SessionID || r.ManifestHash != d || int(r.N) != len(m.Next.Members) || r.RequiredSigners != m.Next.RequiredSigners {
		return tss.ErrAuth
	}
	for i, v := range m.Next.Members {
		if i >= len(r.Members) {
			return tss.ErrAuth
		}
		member := r.Members[i]
		if member.Slot != v.Slot || member.NodeID != v.NodeID || member.PeerID != v.PeerID || member.IdentityPublic != v.IdentityPublic || !bytes.Equal(member.AuthPublic[:], v.DKGAuthPublic) {
			return tss.ErrAuth
		}
	}
	payload, e := PreparePayload(r)
	if e != nil {
		return e
	}
	member, ok := m.Route(f.Header.SenderSlot)
	if !ok || f.Header.Kind != wire.Data || f.Header.Phase != PreparedPhase || f.Header.RecipientSlot != 0 || f.Header.NetworkID != m.NetworkID || f.Header.SessionID != m.SessionID || f.Header.ManifestHash != d || !bytes.Equal(f.Payload, payload) {
		return tss.ErrAuth
	}
	return f.Verify(member.IdentityPublic)
}
func (c ActivationCertificate) Validate() error {
	if e := ValidateAuth(c.Manifest, c.Auth); e != nil {
		return e
	}
	rebuilt, e := NewPublicRoot(c.Manifest, c.Auth, publicResult(c.Root))
	if e != nil {
		return e
	}
	a, e := rebuilt.Canonical()
	if e != nil {
		return e
	}
	b, e := c.Root.Canonical()
	if e != nil || !bytes.Equal(a, b) {
		return tss.ErrConflict
	}
	if len(c.Prepared) != int(c.Root.N) {
		return tss.ErrProtocol
	}
	for i, f := range c.Prepared {
		if f.Header.SenderSlot != uint16(i+1) {
			return tss.ErrProtocol
		}
		if e := ValidatePrepared(c.Manifest, c.Root, f); e != nil {
			return e
		}
	}
	return nil
}
func (c ActivationCertificate) Canonical() ([]byte, error) {
	if e := c.Validate(); e != nil {
		return nil, e
	}
	var b bytes.Buffer
	u16(&b, 1)
	m, e := json.Marshal(c.Manifest)
	if e != nil {
		return nil, tss.ErrConfig
	}
	blob(&b, m)
	// Auth descriptors are already fully represented in the canonical root.
	// Keep a separate ordered section to match the public contract explicitly.
	u16(&b, uint16(len(c.Auth)))
	for _, d := range c.Auth {
		raw, e := json.Marshal(d)
		if e != nil {
			return nil, tss.ErrConfig
		}
		blob(&b, raw)
	}
	r, e := c.Root.Canonical()
	if e != nil {
		return nil, e
	}
	blob(&b, r)
	u16(&b, uint16(len(c.Prepared)))
	for _, f := range c.Prepared {
		raw, e := f.Bytes()
		if e != nil {
			return nil, e
		}
		blob(&b, raw)
	}
	if b.Len() > MaxCertificateBytes {
		return nil, tss.ErrResource
	}
	return b.Bytes(), nil
}
func blob(b *bytes.Buffer, v []byte) {
	_ = binary.Write(b, binary.BigEndian, uint32(len(v)))
	b.Write(v)
}
func (r *reader) blob(max uint32) []byte {
	var n uint32
	if r.err == nil {
		r.err = binary.Read(r.Reader, binary.BigEndian, &n)
	}
	if r.err != nil {
		return nil
	}
	if n > max || n > uint32(r.Len()) {
		r.err = tss.ErrProtocol
		return nil
	}
	out := make([]byte, n)
	r.fixed(out)
	return out
}
func DecodeActivation(raw []byte) (ActivationCertificate, error) {
	var c ActivationCertificate
	if len(raw) > MaxCertificateBytes {
		return c, tss.ErrResource
	}
	r := reader{Reader: bytes.NewReader(raw)}
	if r.u16() != 1 {
		return c, tss.ErrProtocol
	}
	m := r.blob(16384)
	if r.err != nil {
		return c, tss.ErrProtocol
	}
	var e error
	c.Manifest, e = manifest.Decode(m)
	if e != nil {
		return c, e
	}
	n := r.u16()
	if n < 2 || n > 4 {
		return c, tss.ErrProtocol
	}
	for i := 0; i < int(n); i++ {
		raw := r.blob(2048)
		if r.err != nil {
			return c, tss.ErrProtocol
		}
		var d AuthDescriptor
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if e := dec.Decode(&d); e != nil {
			return c, tss.ErrProtocol
		}
		// Require canonical JSON for descriptor bytes, excluding duplicate keys,
		// trailing values, and equivalent but ambiguous spellings.
		canonical, e := json.Marshal(d)
		if e != nil || !bytes.Equal(canonical, raw) {
			return c, tss.ErrProtocol
		}
		c.Auth = append(c.Auth, d)
	}
	root := r.blob(8192)
	if r.err != nil {
		return c, tss.ErrProtocol
	}
	c.Root, e = DecodePublicRoot(root)
	if e != nil {
		return c, e
	}
	if r.u16() != n {
		return c, tss.ErrProtocol
	}
	for i := 0; i < int(n); i++ {
		raw := r.blob(wire.MaxFrameBytes + 4)
		if r.err != nil {
			return c, tss.ErrProtocol
		}
		f, e := wire.DecodeProof(raw)
		if e != nil {
			return c, e
		}
		c.Prepared = append(c.Prepared, f)
	}
	if r.err != nil || r.Len() != 0 {
		return c, tss.ErrProtocol
	}
	if e = c.Validate(); e != nil {
		return ActivationCertificate{}, e
	}
	return c, nil
}
