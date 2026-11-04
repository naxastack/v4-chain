// Package dkg defines public root and activation contracts. No secret share,
// scalar, SDK Config, or wrapping key belongs in these types.
package dkg

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"io"
)

type AuthDescriptor struct {
	Version        uint16
	NetworkID      [32]byte
	NodeID, PeerID string
	IdentityPublic [32]byte
	AuthPublic     [33]byte
	Signature      [64]byte
}
type PublicMember struct {
	Slot           uint16
	NodeID, PeerID string
	IdentityPublic [32]byte
	AuthPublic     [33]byte
	AuthSignature  [64]byte
}
type PublicRoot struct {
	Version                                        uint16
	NetworkID, RootID, OriginSession, ManifestHash [32]byte
	Epoch                                          uint64
	N, RequiredSigners                             uint16
	RootPoint                                      [33]byte
	ChainCode                                      [32]byte
	Members                                        []PublicMember
	VerificationShares                             []adapter.PublicPoint
	CommitmentDigest                               [32]byte
}

func publicResult(r PublicRoot) adapter.PublicResult {
	return adapter.PublicResult{RootPoint: r.RootPoint, ChainCode: r.ChainCode, VerificationShares: r.VerificationShares, CommitmentDigest: r.CommitmentDigest}
}
func u16(b *bytes.Buffer, v uint16) { _ = binary.Write(b, binary.BigEndian, v) }
func text(b *bytes.Buffer, v string) {
	_ = binary.Write(b, binary.BigEndian, uint32(len(v)))
	b.WriteString(v)
}
func authBytes(d AuthDescriptor) ([]byte, error) {
	if d.Version != 1 || len(d.NodeID) == 0 || len(d.NodeID) > 64 || len(d.PeerID) == 0 || len(d.PeerID) > 128 {
		return nil, tss.ErrConfig
	}
	var b bytes.Buffer
	b.WriteString("naxa/tss/dkg-auth/v1")
	u16(&b, d.Version)
	b.Write(d.NetworkID[:])
	text(&b, d.NodeID)
	text(&b, d.PeerID)
	b.Write(d.IdentityPublic[:])
	b.Write(d.AuthPublic[:])
	return b.Bytes(), nil
}
func SignAuth(network [32]byte, node, peerID string, identity [32]byte, auth [33]byte, signer wire.Signer) (AuthDescriptor, error) {
	d := AuthDescriptor{Version: 1, NetworkID: network, NodeID: node, PeerID: peerID, IdentityPublic: identity, AuthPublic: auth}
	raw, e := authBytes(d)
	if e != nil {
		return AuthDescriptor{}, e
	}
	sig, e := signer.Sign(raw)
	if e != nil || len(sig) != 64 {
		return AuthDescriptor{}, tss.ErrAuth
	}
	copy(d.Signature[:], sig)
	if e = d.Validate(); e != nil {
		return AuthDescriptor{}, e
	}
	return d, nil
}
func (d AuthDescriptor) Validate() error {
	raw, e := authBytes(d)
	if e != nil {
		return e
	}
	p := curve.Secp256k1{}.NewPoint()
	if e = p.UnmarshalBinary(d.AuthPublic[:]); e != nil || p.IsIdentity() {
		return tss.ErrAuth
	}
	key, e := crypto.UnmarshalEd25519PublicKey(d.IdentityPublic[:])
	if e != nil {
		return tss.ErrAuth
	}
	id, e := peer.IDFromPublicKey(key)
	if e != nil || id.String() != d.PeerID {
		return tss.ErrAuth
	}
	if !ed25519.Verify(ed25519.PublicKey(d.IdentityPublic[:]), raw, d.Signature[:]) {
		return tss.ErrAuth
	}
	return nil
}
func ValidateAuth(m manifest.Manifest, descriptors []AuthDescriptor) error {
	if e := m.ValidateRuntime(); e != nil {
		return e
	}
	if m.Operation != manifest.DKG || len(descriptors) != len(m.Next.Members) {
		return tss.ErrConfig
	}
	for i, v := range m.Next.Members {
		d := descriptors[i]
		if e := d.Validate(); e != nil {
			return e
		}
		if d.NetworkID != m.NetworkID || d.NodeID != v.NodeID || d.PeerID != v.PeerID || d.IdentityPublic != v.IdentityPublic || !bytes.Equal(d.AuthPublic[:], v.DKGAuthPublic) {
			return tss.ErrAuth
		}
	}
	return nil
}
func NewPublicRoot(m manifest.Manifest, descriptors []AuthDescriptor, p adapter.PublicResult) (PublicRoot, error) {
	var r PublicRoot
	if e := ValidateAuth(m, descriptors); e != nil {
		return r, e
	}
	h, e := m.Digest()
	if e != nil {
		return r, e
	}
	r = PublicRoot{Version: 1, NetworkID: m.NetworkID, OriginSession: m.SessionID, ManifestHash: h, Epoch: 1, N: uint16(len(m.Next.Members)), RequiredSigners: m.Next.RequiredSigners, RootPoint: p.RootPoint, ChainCode: p.ChainCode, VerificationShares: append([]adapter.PublicPoint(nil), p.VerificationShares...), CommitmentDigest: p.CommitmentDigest}
	for i, v := range m.Next.Members {
		d := descriptors[i]
		r.Members = append(r.Members, PublicMember{Slot: v.Slot, NodeID: v.NodeID, PeerID: v.PeerID, IdentityPublic: v.IdentityPublic, AuthPublic: d.AuthPublic, AuthSignature: d.Signature})
	}
	r.RootID = rootID(r)
	_, e = r.Canonical()
	return r, e
}
func rootID(r PublicRoot) [32]byte {
	var b bytes.Buffer
	b.WriteString("naxa/tss/root/id/v1")
	b.Write(r.NetworkID[:])
	b.Write(r.OriginSession[:])
	b.Write(r.RootPoint[:])
	b.Write(r.ChainCode[:])
	return sha256.Sum256(b.Bytes())
}
func point(raw [33]byte) bool {
	p := curve.Secp256k1{}.NewPoint()
	return p.UnmarshalBinary(raw[:]) == nil && !p.IsIdentity()
}
func (r PublicRoot) Canonical() ([]byte, error) {
	if r.Version != 1 || r.Epoch != 1 || r.N < 2 || r.N > 4 || r.RequiredSigners < 2 || r.RequiredSigners > r.N || len(r.Members) != int(r.N) || len(r.VerificationShares) != int(r.N) || r.RootID != rootID(r) || !point(r.RootPoint) {
		return nil, tss.ErrConfig
	}
	var b bytes.Buffer
	u16(&b, r.Version)
	b.Write(r.NetworkID[:])
	b.Write(r.RootID[:])
	b.Write(r.OriginSession[:])
	b.Write(r.ManifestHash[:])
	_ = binary.Write(&b, binary.BigEndian, r.Epoch)
	u16(&b, r.N)
	u16(&b, r.RequiredSigners)
	b.Write(r.RootPoint[:])
	b.Write(r.ChainCode[:])
	u16(&b, r.N)
	nodes := map[string]bool{}
	peers := map[string]bool{}
	auths := map[[33]byte]bool{}
	for i, v := range r.Members {
		if v.Slot != uint16(i+1) || nodes[v.NodeID] || peers[v.PeerID] || auths[v.AuthPublic] {
			return nil, tss.ErrConfig
		}
		d := AuthDescriptor{1, r.NetworkID, v.NodeID, v.PeerID, v.IdentityPublic, v.AuthPublic, v.AuthSignature}
		if e := d.Validate(); e != nil {
			return nil, e
		}
		nodes[v.NodeID] = true
		peers[v.PeerID] = true
		auths[v.AuthPublic] = true
		u16(&b, v.Slot)
		text(&b, v.NodeID)
		text(&b, v.PeerID)
		b.Write(v.IdentityPublic[:])
		b.Write(v.AuthPublic[:])
		b.Write(v.AuthSignature[:])
	}
	u16(&b, r.N)
	for i, v := range r.VerificationShares {
		if v.Slot != uint16(i+1) || !point(v.Point) {
			return nil, tss.ErrConfig
		}
		u16(&b, v.Slot)
		b.Write(v.Point[:])
	}
	b.Write(r.CommitmentDigest[:])
	return b.Bytes(), nil
}
func (r PublicRoot) Digest() ([32]byte, error) {
	raw, e := r.Canonical()
	if e != nil {
		return [32]byte{}, e
	}
	return sha256.Sum256(append([]byte("naxa/tss/root/public/v1"), raw...)), nil
}

type reader struct {
	*bytes.Reader
	err error
}

func (r *reader) fixed(dst []byte) {
	if r.err == nil {
		_, r.err = io.ReadFull(r.Reader, dst)
	}
}
func (r *reader) u16() uint16 {
	var v uint16
	if r.err == nil {
		r.err = binary.Read(r.Reader, binary.BigEndian, &v)
	}
	return v
}
func (r *reader) text(max uint32) string {
	var n uint32
	if r.err == nil {
		r.err = binary.Read(r.Reader, binary.BigEndian, &n)
	}
	if r.err != nil {
		return ""
	}
	if n > max || n > uint32(r.Len()) {
		r.err = tss.ErrProtocol
		return ""
	}
	raw := make([]byte, n)
	r.fixed(raw)
	return string(raw)
}
func DecodePublicRoot(raw []byte) (PublicRoot, error) {
	var v PublicRoot
	if len(raw) > 8192 {
		return v, tss.ErrResource
	}
	r := reader{Reader: bytes.NewReader(raw)}
	v.Version = r.u16()
	r.fixed(v.NetworkID[:])
	r.fixed(v.RootID[:])
	r.fixed(v.OriginSession[:])
	r.fixed(v.ManifestHash[:])
	if r.err == nil {
		r.err = binary.Read(r.Reader, binary.BigEndian, &v.Epoch)
	}
	v.N = r.u16()
	v.RequiredSigners = r.u16()
	r.fixed(v.RootPoint[:])
	r.fixed(v.ChainCode[:])
	n := r.u16()
	if n < 2 || n > 4 || n != v.N {
		return v, tss.ErrProtocol
	}
	for i := 0; i < int(n); i++ {
		m := PublicMember{Slot: r.u16(), NodeID: r.text(64), PeerID: r.text(128)}
		r.fixed(m.IdentityPublic[:])
		r.fixed(m.AuthPublic[:])
		r.fixed(m.AuthSignature[:])
		v.Members = append(v.Members, m)
	}
	if r.u16() != n {
		return v, tss.ErrProtocol
	}
	for i := 0; i < int(n); i++ {
		p := adapter.PublicPoint{Slot: r.u16()}
		r.fixed(p.Point[:])
		v.VerificationShares = append(v.VerificationShares, p)
	}
	r.fixed(v.CommitmentDigest[:])
	if r.err != nil || r.Len() != 0 {
		return PublicRoot{}, tss.ErrProtocol
	}
	canonical, e := v.Canonical()
	if e != nil {
		return PublicRoot{}, e
	}
	if !bytes.Equal(raw, canonical) {
		return PublicRoot{}, tss.ErrProtocol
	}
	return v, nil
}
