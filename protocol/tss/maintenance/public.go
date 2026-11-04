// Package maintenance defines public epoch activation certificates. Secrets
// remain in the owning worker's encrypted store, never in these records.
package maintenance

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	bridge "github.com/dydxprotocol/v4-chain/protocol/tss/maintenance/kyber"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"io"
)

const PreparedPhase uint16 = 110
const CandidatePhase uint16 = 111
const ActivationPhase uint16 = 112
const MaxHistoryBytes = 512 << 10
const MaxCertificateBytes = 60 << 10
const MaxEpochs = 16

type PublicContext = bridge.PublicContext
type Certificate struct {
	Manifest  manifest.Manifest
	Old, Next PublicContext
	Prepared  []wire.Frame
}
type History struct {
	Initial dkg.ActivationCertificate
	Steps   []Certificate
}

func equal(a, b interface{}) bool {
	x, e := json.Marshal(a)
	if e != nil {
		return false
	}
	y, e := json.Marshal(b)
	return e == nil && bytes.Equal(x, y)
}
func Decode(raw []byte, out interface{}, max int) error {
	if len(raw) == 0 || len(raw) > max {
		return tss.ErrResource
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(out) != nil {
		return tss.ErrProtocol
	}
	var extra interface{}
	if dec.Decode(&extra) != io.EOF {
		return tss.ErrProtocol
	}
	canonical, e := json.Marshal(out)
	if e != nil || !bytes.Equal(canonical, raw) {
		return tss.ErrProtocol
	}
	return nil
}
func Digest(p PublicContext) ([32]byte, error) {
	if p.RootID == ([32]byte{}) || p.NetworkID == ([32]byte{}) || len(p.Committee.Members) != len(p.Shares) || p.Committee.RequiredSigners != p.Required {
		return [32]byte{}, tss.ErrConfig
	}
	if _, e := p.Coefficients(); e != nil {
		return [32]byte{}, e
	}
	raw, e := json.Marshal(p)
	if e != nil {
		return [32]byte{}, tss.ErrProtocol
	}
	return sha256.Sum256(append([]byte("naxa/tss/public-epoch/v1"), raw...)), nil
}
func FromInitial(c dkg.ActivationCertificate) (PublicContext, error) {
	if _, e := c.Canonical(); e != nil {
		return PublicContext{}, e
	}
	r := c.Root
	p := PublicContext{NetworkID: r.NetworkID, RootID: r.RootID, Epoch: r.Epoch, Required: r.RequiredSigners, RootPoint: r.RootPoint, ChainCode: r.ChainCode, Shares: r.VerificationShares, Committee: c.Manifest.Next}
	if _, e := Digest(p); e != nil {
		return PublicContext{}, e
	}
	return p, nil
}

func ValidateTransition(m manifest.Manifest, old, next PublicContext) error {
	if e := m.ValidateTransport(); e != nil {
		return e
	}
	if m.Operation != manifest.Refresh && m.Operation != manifest.Reshare {
		return tss.ErrOperationNotImplemented
	}
	if _, e := Digest(old); e != nil {
		return e
	}
	if _, e := Digest(next); e != nil {
		return e
	}
	if old.NetworkID != m.NetworkID || old.Epoch != m.OldEpoch || next.Epoch != m.NextEpoch || next.RootID != old.RootID || next.NetworkID != old.NetworkID || next.RootPoint != old.RootPoint || next.ChainCode != old.ChainCode || !bytes.Equal(m.RootPoint, old.RootPoint[:]) || !bytes.Equal(m.ChainCode, old.ChainCode[:]) || !equal(old.Committee, m.Old) || !equal(next.Committee, m.Next) {
		return tss.ErrConflict
	}
	// Public derivation is independently recomputed, never copied from a worker.
	for i := uint32(0); i < 10; i++ {
		a, e := bitcoin.DerivePath(bitcoin.PublicRoot{Point: old.RootPoint, ChainCode: old.ChainCode}, []uint32{0, i})
		if e != nil {
			return e
		}
		b, e := bitcoin.DerivePath(bitcoin.PublicRoot{Point: next.RootPoint, ChainCode: next.ChainCode}, []uint32{0, i})
		if e != nil {
			return e
		}
		x, e := bitcoin.BuildOutput(a)
		if e != nil {
			return e
		}
		y, e := bitcoin.BuildOutput(b)
		if e != nil || !equal(x, y) {
			return tss.ErrConflict
		}
	}
	return nil
}

func PreparePayload(m manifest.Manifest, old, next PublicContext) ([]byte, error) {
	if e := ValidateTransition(m, old, next); e != nil {
		return nil, e
	}
	md, e := m.Digest()
	if e != nil {
		return nil, e
	}
	a, e := Digest(old)
	if e != nil {
		return nil, e
	}
	b, e := Digest(next)
	if e != nil {
		return nil, e
	}
	raw := append([]byte("naxa/tss/epoch-prepared/v1"), md[:]...)
	raw = append(raw, a[:]...)
	raw = append(raw, b[:]...)
	digest := sha256.Sum256(raw)
	return digest[:], nil
}
func ValidateVote(m manifest.Manifest, old, next PublicContext, f wire.Frame) error {
	payload, e := PreparePayload(m, old, next)
	if e != nil {
		return e
	}
	hash, e := m.Digest()
	if e != nil {
		return e
	}
	member, ok := m.Route(f.Header.SenderSlot)
	if !ok || f.Header.Kind != wire.Data || f.Header.RecipientSlot != 0 || f.Header.Phase != PreparedPhase || f.Header.NetworkID != m.NetworkID || f.Header.SessionID != m.SessionID || f.Header.ManifestHash != hash || f.Header.Sequence == 0 || !bytes.Equal(f.Payload, payload) {
		return tss.ErrAuth
	}
	return f.Verify(member.IdentityPublic)
}
func (c Certificate) Canonical() ([]byte, error) {
	if len(c.Prepared) != len(c.Manifest.Participants) {
		return nil, tss.ErrAuth
	}
	if e := ValidateTransition(c.Manifest, c.Old, c.Next); e != nil {
		return nil, e
	}
	for i, f := range c.Prepared {
		if f.Header.SenderSlot != uint16(i+1) {
			return nil, tss.ErrAuth
		}
		if e := ValidateVote(c.Manifest, c.Old, c.Next, f); e != nil {
			return nil, e
		}
	}
	raw, e := json.Marshal(c)
	if e != nil {
		return nil, tss.ErrProtocol
	}
	if len(raw) > MaxCertificateBytes {
		return nil, tss.ErrResource
	}
	return raw, nil
}
func (h History) Current() (PublicContext, error) {
	if len(h.Steps) > MaxEpochs {
		return PublicContext{}, tss.ErrResource
	}
	p, e := FromInitial(h.Initial)
	if e != nil {
		return PublicContext{}, e
	}
	for _, c := range h.Steps {
		if !equal(p, c.Old) {
			return PublicContext{}, tss.ErrConflict
		}
		if _, e = c.Canonical(); e != nil {
			return PublicContext{}, e
		}
		p = c.Next
	}
	return p, nil
}
func (h History) Canonical() ([]byte, error) {
	if _, e := h.Current(); e != nil {
		return nil, e
	}
	if len(h.Steps) == 0 {
		h.Steps = nil
	}
	raw, e := json.Marshal(h)
	if e != nil {
		return nil, tss.ErrProtocol
	}
	if len(raw) > MaxHistoryBytes {
		return nil, tss.ErrResource
	}
	return raw, nil
}
