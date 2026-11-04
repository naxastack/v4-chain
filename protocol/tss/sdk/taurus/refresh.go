package taurus

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/session"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/math/polynomial"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
)

func copyNativePoint(p curve.Point) (curve.Point, error) {
	v, ok := p.(*curve.Secp256k1Point)
	if !ok || v == nil || v.IsIdentity() {
		return nil, tss.ErrConfig
	}
	return curve.Secp256k1{}.NewPoint().(*curve.Secp256k1Point).Set(v), nil
}
func NewRefreshDriver(m manifest.Manifest, local uint16, cfg *frost.Config, rootID [32]byte) (*Driver, error) {
	if rootID == ([32]byte{}) {
		return nil, tss.ErrConfig
	}
	if m.Operation != manifest.Refresh {
		return nil, tss.ErrOperationNotImplemented
	}
	if e := m.ValidateTransport(); e != nil {
		return nil, e
	}
	for _, r := range m.Participants {
		if !r.OldDealer || !r.NewReceiver {
			return nil, tss.ErrConfig
		}
	}
	raw, e := json.Marshal(m)
	if e != nil {
		return nil, e
	}
	m, e = manifest.Decode(raw)
	if e != nil {
		return nil, e
	}
	member, ok := m.Route(local)
	if !ok || cfg == nil || cfg.PrivateShare == nil || cfg.VerificationShares == nil || len(cfg.VerificationShares.Points) != len(m.Next.Members) || cfg.Threshold != int(m.Next.RequiredSigners)-1 || !bytes.Equal(cfg.ChainKey, m.ChainCode) {
		return nil, tss.ErrConfig
	}
	secret, ok := cfg.PrivateShare.(*curve.Secp256k1Scalar)
	if !ok || secret == nil || secret.IsZero() {
		return nil, tss.ErrConfig
	}
	point, e := copyNativePoint(cfg.PublicKey)
	if e != nil {
		return nil, e
	}
	encoded, e := point.MarshalBinary()
	if e != nil || !bytes.Equal(encoded, m.RootPoint) {
		return nil, tss.ErrAuth
	}
	ids := make([]party.ID, len(m.Next.Members))
	public := map[party.ID]curve.Point{}
	for i := range ids {
		numeric, _ := manifest.SDKPartyID(uint16(i + 1))
		ids[i] = party.ID(string(numeric[:]))
		p, e := copyNativePoint(cfg.VerificationShares.Points[ids[i]])
		if e != nil {
			return nil, e
		}
		public[ids[i]] = p
	}
	if member.Slot < 1 || int(member.Slot) > len(ids) || cfg.ID != ids[member.Slot-1] || !secret.ActOnBase().Equal(public[cfg.ID]) {
		return nil, tss.ErrAuth
	}
	old := &frost.Config{ID: cfg.ID, Threshold: cfg.Threshold, PrivateShare: curve.Secp256k1{}.NewScalar().Set(secret), PublicKey: point, ChainKey: bytes.Clone(cfg.ChainKey), VerificationShares: party.NewPointMap(public)}
	// The native refresh never changes the root key. Its independently generated
	// auxiliary C_l is not adopted as a new HD chain code by this adapter.
	input, e := m.Digest()
	if e != nil {
		return nil, e
	}
	bound := append([]byte("naxa/tss/refresh/start/v1"), input[:]...)
	bound = append(bound, rootID[:]...)
	binding := sha256.Sum256(bound)
	h, desc, e := frost.NewRefreshSession(old, ids, binding[:])
	if e != nil {
		return nil, tss.ErrProtocol
	}
	return &Driver{h: h, c: &Codec{m: m, local: local, desc: desc}, seen: map[messageKey][32]byte{}, own: map[messageKey][32]byte{}, certified: map[messageKey]bool{}, commitments: map[uint16]*polynomial.Exponent{}, rawCommitments: map[uint16][]byte{}, previous: old}, nil
}

func NewRefreshBridge(m manifest.Manifest, local uint16, signer wire.Signer, journal session.EchoRecorder, next func() uint32, cfg *frost.Config, rootID [32]byte) (*Bridge, error) {
	b, e := session.NewBroadcast(m, local, signer, journal, next)
	if e != nil {
		return nil, e
	}
	d, e := NewRefreshDriver(m, local, cfg, rootID)
	if e != nil {
		return nil, e
	}
	return &Bridge{m: m, local: local, signer: signer, next: next, broadcast: b, driver: d}, nil
}

// RefreshResult returns a candidate, not an activated epoch. Its owner must
// validate exact polynomial degree and persist a fully signed activation cert.
func (d *Driver) RefreshResult() (*frost.Config, PublicResult, error) {
	var p PublicResult
	if d.c.m.Operation != manifest.Refresh {
		return nil, p, tss.ErrOperationNotImplemented
	}
	n := len(d.c.m.Next.Members)
	if !d.closed || len(d.certified) != 2*n || len(d.commitments) != n {
		return nil, p, ErrNotReady
	}
	r, e := d.h.Result()
	if e != nil {
		return nil, p, tss.ErrProtocol
	}
	cfg, ok := r.(*frost.Config)
	if !ok || cfg == nil || cfg.PrivateShare == nil || cfg.PublicKey == nil || cfg.VerificationShares == nil || cfg.ID != d.previous.ID || cfg.Threshold != d.previous.Threshold || len(cfg.VerificationShares.Points) != n {
		return nil, p, tss.ErrProtocol
	}
	exps := make([]*polynomial.Exponent, 0, n)
	var transcript bytes.Buffer
	transcript.WriteString("naxa/tss/refresh/commitments/v1")
	for slot := uint16(1); int(slot) <= n; slot++ {
		exps = append(exps, d.commitments[slot])
		transcript.Write(d.rawCommitments[slot])
	}
	sum, e := polynomial.Sum(exps)
	if e != nil || sum.Degree() != cfg.Threshold || !sum.Constant().IsIdentity() {
		return nil, p, tss.ErrProtocol
	}
	key, e := copyNativePoint(cfg.PublicKey)
	if e != nil {
		return nil, p, e
	}
	if !key.Equal(d.previous.PublicKey) {
		return nil, p, tss.ErrConflict
	}
	for slot := uint16(1); int(slot) <= n; slot++ {
		id, _ := manifest.SDKPartyID(slot)
		pid := party.ID(string(id[:]))
		actual, e := copyNativePoint(cfg.VerificationShares.Points[pid])
		if e != nil {
			return nil, p, e
		}
		expected := sum.Evaluate(pid.Scalar(curve.Secp256k1{})).Add(d.previous.VerificationShares.Points[pid])
		if !actual.Equal(expected) {
			return nil, p, tss.ErrProtocol
		}
		raw, e := actual.MarshalBinary()
		if e != nil || len(raw) != 33 {
			return nil, p, tss.ErrProtocol
		}
		v := PublicPoint{Slot: slot}
		copy(v.Point[:], raw)
		p.VerificationShares = append(p.VerificationShares, v)
	}
	if cfg.PrivateShare.IsZero() || !cfg.PrivateShare.ActOnBase().Equal(cfg.VerificationShares.Points[cfg.ID]) {
		return nil, p, tss.ErrProtocol
	}
	cfg.ChainKey = bytes.Clone(d.previous.ChainKey)
	copy(p.ChainCode[:], cfg.ChainKey)
	raw, e := key.MarshalBinary()
	if e != nil {
		return nil, p, e
	}
	copy(p.RootPoint[:], raw)
	p.CommitmentDigest = sha256.Sum256(transcript.Bytes())
	return cfg, p, nil
}
