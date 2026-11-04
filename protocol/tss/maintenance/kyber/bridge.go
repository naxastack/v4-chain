// Package kyber bridges one local Taurus share and public verification points
// to the controlled resharing implementation. It never gathers private shares.
package kyber

import (
	"bytes"
	"math"
	"reflect"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	secp "github.com/dydxprotocol/v4-chain/protocol/tss/third_party/chainlinksecp"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
	api "go.dedis.ch/kyber/v3"
	"go.dedis.ch/kyber/v3/share"
	dkg "go.dedis.ch/kyber/v3/share/dkg/pedersen"
)

type PublicContext struct {
	NetworkID, RootID [32]byte
	Committee         manifest.Committee
	Epoch             uint64
	Required          uint16
	RootPoint         [33]byte
	ChainCode         [32]byte
	Shares            []adapter.PublicPoint
}

func NewSuite() *secp.SuiteSecp256k1 { return secp.NewBlakeKeccackSecp256k1() }

// DecodePoint accepts Bitcoin-style finite encodings, plus exactly Zero33 only
// when the caller explicitly permits an internal coefficient identity.
func DecodePoint(raw [33]byte, allowIdentity bool) (api.Point, error) {
	s := NewSuite()
	if raw == ([33]byte{}) {
		if !allowIdentity {
			return nil, tss.ErrConfig
		}
		return s.Point().Null(), nil
	}
	if raw[0] != 2 && raw[0] != 3 {
		return nil, tss.ErrConfig
	}
	encoded := make([]byte, 33)
	copy(encoded, raw[1:])
	encoded[32] = raw[0] - 2
	p := s.Point()
	if err := p.UnmarshalBinary(encoded); err != nil {
		return nil, tss.ErrConfig
	}
	if p.Equal(s.Point().Null()) {
		return nil, tss.ErrConfig
	}
	return p, nil
}
func EncodePoint(p api.Point, allowIdentity bool) ([33]byte, error) {
	var out [33]byte
	s := NewSuite()
	if p == nil || reflect.TypeOf(p) != reflect.TypeOf(s.Point()) || reflect.ValueOf(p).IsNil() {
		return out, tss.ErrConfig
	}
	raw, err := p.MarshalBinary()
	if err != nil || len(raw) != 33 {
		return out, tss.ErrConfig
	}
	q := s.Point()
	if q.UnmarshalBinary(raw) != nil {
		return out, tss.ErrConfig
	}
	if q.Equal(s.Point().Null()) {
		if !allowIdentity {
			return out, tss.ErrConfig
		}
		return out, nil
	}
	out[0] = raw[32] + 2
	copy(out[1:], raw[:32])
	return out, nil
}
func nativePoint(p curve.Point) ([33]byte, error) {
	var out [33]byte
	v, ok := p.(*curve.Secp256k1Point)
	if !ok || v == nil || v.IsIdentity() {
		return out, tss.ErrConfig
	}
	// The SDK's MarshalBinary may normalize its receiver; clone coordinates.
	q := curve.Secp256k1{}.NewPoint().(*curve.Secp256k1Point).Set(v)
	raw, err := q.MarshalBinary()
	if err != nil || len(raw) != 33 {
		return out, tss.ErrConfig
	}
	copy(out[:], raw)
	if _, err := DecodePoint(out, false); err != nil {
		return [33]byte{}, err
	}
	return out, nil
}
func numericID(slot uint16) (party.ID, error) {
	raw, err := manifest.SDKPartyID(slot)
	if err != nil {
		return "", err
	}
	return party.ID(string(raw[:])), nil
}

// Coefficients recovers only a PUBLIC polynomial. Checking every supplied point
// and the actual leading coefficient prevents silently accepting a lower t.
func (c PublicContext) Coefficients() ([]api.Point, error) {
	n := len(c.Shares)
	if c.Epoch == 0 || c.Epoch == math.MaxUint64 || n < 2 || n > 4 || c.Required < 2 || int(c.Required) > n {
		return nil, tss.ErrConfig
	}
	root, err := DecodePoint(c.RootPoint, false)
	if err != nil {
		return nil, err
	}
	points := make([]*share.PubShare, n)
	for i, v := range c.Shares {
		if v.Slot != uint16(i+1) {
			return nil, tss.ErrConfig
		}
		p, err := DecodePoint(v.Point, false)
		if err != nil {
			return nil, err
		}
		points[i] = &share.PubShare{I: i, V: p}
	}
	s := NewSuite()
	poly, err := share.RecoverPubPoly(s, points, int(c.Required), n)
	if err != nil {
		return nil, tss.ErrProtocol
	}
	_, coeffs := poly.Info()
	if len(coeffs) != int(c.Required) || !coeffs[0].Equal(root) || coeffs[len(coeffs)-1].Equal(s.Point().Null()) {
		return nil, tss.ErrConfig
	}
	for _, p := range points {
		if !poly.Eval(p.I).V.Equal(p.V) {
			return nil, tss.ErrConfig
		}
	}
	return coeffs, nil
}

func ImportLocal(old PublicContext, slot uint16, cfg *frost.Config) (*share.PriShare, error) {
	if _, err := old.Coefficients(); err != nil {
		return nil, err
	}
	n := len(old.Shares)
	if slot < 1 || int(slot) > n || cfg == nil || cfg.PrivateShare == nil || cfg.VerificationShares == nil || len(cfg.VerificationShares.Points) != n || cfg.Threshold != int(old.Required)-1 || !bytes.Equal(cfg.ChainKey, old.ChainCode[:]) {
		return nil, tss.ErrConfig
	}
	id, err := numericID(slot)
	if err != nil || cfg.ID != id {
		return nil, tss.ErrAuth
	}
	root, err := nativePoint(cfg.PublicKey)
	if err != nil || root != old.RootPoint {
		return nil, tss.ErrConfig
	}
	for _, v := range old.Shares {
		other, err := numericID(v.Slot)
		if err != nil {
			return nil, err
		}
		p, err := nativePoint(cfg.VerificationShares.Points[other])
		if err != nil || p != v.Point {
			return nil, tss.ErrConfig
		}
	}
	secret, ok := cfg.PrivateShare.(*curve.Secp256k1Scalar)
	if !ok || secret == nil || secret.IsZero() {
		return nil, tss.ErrConfig
	}
	own, err := nativePoint(secret.ActOnBase())
	if err != nil || own != old.Shares[slot-1].Point {
		return nil, tss.ErrAuth
	}
	raw, err := secret.MarshalBinary()
	if err != nil {
		return nil, tss.ErrProtocol
	}
	defer clear(raw)
	local := NewSuite().Scalar()
	if local.UnmarshalBinary(raw) != nil {
		return nil, tss.ErrConfig
	}
	return &share.PriShare{I: int(slot) - 1, V: local}, nil
}

func ExportLocal(old PublicContext, result *dkg.DistKeyShare, n, t, slot uint16) (*frost.Config, PublicContext, error) {
	var next PublicContext
	if _, err := old.Coefficients(); err != nil {
		return nil, next, err
	}
	if n < 2 || n > 4 || t < 2 || t > n || slot < 1 || slot > n || result == nil || result.Share == nil || result.Share.V == nil || result.Share.I != int(slot)-1 || len(result.Commits) != int(t) {
		return nil, next, tss.ErrConfig
	}
	s := NewSuite()
	coeffs := make([]api.Point, t)
	for i, p := range result.Commits {
		raw, err := EncodePoint(p, i > 0 && i < int(t)-1)
		if err != nil {
			return nil, next, err
		}
		coeffs[i], err = DecodePoint(raw, i > 0 && i < int(t)-1)
		if err != nil {
			return nil, next, err
		}
	}
	root, err := EncodePoint(coeffs[0], false)
	if err != nil || root != old.RootPoint {
		return nil, next, tss.ErrConflict
	}
	raw, err := result.Share.V.MarshalBinary()
	if err != nil || len(raw) != 32 {
		return nil, next, tss.ErrConfig
	}
	defer clear(raw)
	local := s.Scalar()
	if local.UnmarshalBinary(raw) != nil || local.Equal(s.Scalar().Zero()) {
		return nil, next, tss.ErrConfig
	}
	poly := share.NewPubPoly(s, nil, coeffs)
	if !poly.Check(&share.PriShare{I: int(slot) - 1, V: local}) {
		return nil, next, tss.ErrAuth
	}
	g := curve.Secp256k1{}
	secret := g.NewScalar()
	if secret.UnmarshalBinary(raw) != nil {
		return nil, next, tss.ErrProtocol
	}
	points := map[party.ID]curve.Point{}
	next = PublicContext{NetworkID: old.NetworkID, RootID: old.RootID, Epoch: old.Epoch + 1, Required: t, RootPoint: old.RootPoint, ChainCode: old.ChainCode}
	for i := uint16(1); i <= n; i++ {
		public, err := EncodePoint(poly.Eval(int(i)-1).V, false)
		if err != nil {
			return nil, PublicContext{}, err
		}
		point := g.NewPoint()
		if point.UnmarshalBinary(public[:]) != nil {
			return nil, PublicContext{}, tss.ErrProtocol
		}
		id, _ := numericID(i)
		points[id] = point
		next.Shares = append(next.Shares, adapter.PublicPoint{Slot: i, Point: public})
	}
	key := g.NewPoint()
	if key.UnmarshalBinary(root[:]) != nil {
		return nil, PublicContext{}, tss.ErrProtocol
	}
	id, _ := numericID(slot)
	cfg := &frost.Config{ID: id, Threshold: int(t) - 1, PrivateShare: secret, PublicKey: key, ChainKey: bytes.Clone(old.ChainCode[:]), VerificationShares: party.NewPointMap(points)}
	if _, err := ImportLocal(next, slot, cfg); err != nil {
		return nil, PublicContext{}, err
	}
	return cfg, next, nil
}
