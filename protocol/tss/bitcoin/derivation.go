// Package bitcoin contains public derivation and single-share Taproot adaptation.
// It never gathers private configurations or authorizes chain payments.
package bitcoin

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/binary"
	"errors"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/txscript"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/taproot"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
)

type ChildStep struct {
	Offset    [32]byte
	ChainCode [32]byte
	Point     [33]byte
}
type PublicRoot struct {
	Point     [33]byte
	ChainCode [32]byte
}

var group = curve.Secp256k1{}
var errInvalid = errors.New("invalid derivation or local configuration")

func pointCopy(p curve.Point) curve.Point {
	return group.NewPoint().(*curve.Secp256k1Point).Set(p)
}
func scalarCopy(s curve.Scalar) curve.Scalar { return group.NewScalar().Set(s) }
func cloneConfig(c *frost.Config) *frost.Config {
	points := make(map[party.ID]curve.Point, len(c.VerificationShares.Points))
	for id, p := range c.VerificationShares.Points {
		points[id] = pointCopy(p)
	}
	return &frost.Config{ID: c.ID, Threshold: c.Threshold, PrivateShare: scalarCopy(c.PrivateShare), PublicKey: pointCopy(c.PublicKey), ChainKey: bytes.Clone(c.ChainKey), VerificationShares: party.NewPointMap(points)}
}

type DerivationPlan struct {
	Root  PublicRoot
	Path  []uint32
	Steps []ChildStep
	Leaf  PublicRoot
}
type OutputPlan struct {
	Key                    [32]byte
	Tweak                  [32]byte
	InternalOdd, OutputOdd bool
	Address                string
	Script                 []byte
}

func strictScalar(b []byte) (curve.Scalar, error) {
	s := group.NewScalar()
	if len(b) != 32 || s.UnmarshalBinary(b) != nil {
		return nil, errors.New("invalid scalar range")
	}
	return s, nil
}
func strictPoint(b []byte) (curve.Point, error) {
	if len(b) != 33 || (b[0] != 2 && b[0] != 3) {
		return nil, errInvalid
	}
	if _, e := btcec.ParsePubKey(b); e != nil {
		return nil, errInvalid
	}
	p := group.NewPoint()
	if p.UnmarshalBinary(b) != nil || p.IsIdentity() {
		return nil, errInvalid
	}
	return p, nil
}
func DerivePath(root PublicRoot, path []uint32) (DerivationPlan, error) {
	return derivePath(root, path, nil)
}

// inject is an unexported test hook for otherwise unreachable public HMAC boundaries.
func derivePath(root PublicRoot, path []uint32, inject func([]byte) []byte) (DerivationPlan, error) {
	plan := DerivationPlan{Root: root, Path: append([]uint32(nil), path...), Leaf: root}
	if len(path) == 0 || len(path) > 8 {
		return plan, errors.New("invalid path")
	}
	k, e := strictPoint(root.Point[:])
	if e != nil {
		return plan, e
	}
	c := root.ChainCode
	for depth, index := range path {
		if index >= 1<<31 {
			return DerivationPlan{}, errors.New("hardened path unsupported")
		}
		kb, e := pointCopy(k).MarshalBinary()
		if e != nil {
			return DerivationPlan{}, errInvalid
		}
		var idx [4]byte
		binary.BigEndian.PutUint32(idx[:], index)
		h := hmac.New(sha512.New, c[:])
		h.Write(kb)
		h.Write(idx[:])
		raw := h.Sum(nil)
		if inject != nil {
			raw = inject(raw)
		}
		if len(raw) != 64 {
			return DerivationPlan{}, errInvalid
		}
		u, e := strictScalar(raw[:32])
		if e != nil {
			return DerivationPlan{}, &DerivationError{Step: depth, Kind: ErrInvalidChild}
		}
		next := k.Add(u.ActOnBase())
		if next.IsIdentity() {
			return DerivationPlan{}, &DerivationError{Step: depth, Kind: ErrInvalidChild}
		}
		step := ChildStep{}
		copy(step.Offset[:], raw[:32])
		copy(step.ChainCode[:], raw[32:])
		enc, _ := next.MarshalBinary()
		copy(step.Point[:], enc)
		plan.Steps = append(plan.Steps, step)
		k = next
		c = step.ChainCode
		plan.Leaf = PublicRoot{Point: step.Point, ChainCode: c}
	}
	return plan, nil
}
func BuildOutput(plan DerivationPlan) (OutputPlan, error) { return buildOutput(plan, nil) }
func buildOutput(plan DerivationPlan, inject func([]byte) []byte) (OutputPlan, error) {
	var out OutputPlan
	k, e := strictPoint(plan.Leaf.Point[:])
	if e != nil {
		return out, e
	}
	p := k.(*curve.Secp256k1Point)
	out.InternalOdd = !p.HasEvenY()
	if out.InternalOdd {
		p = p.Negate().(*curve.Secp256k1Point)
	}
	raw := taproot.TaggedHash("TapTweak", p.XBytes())
	if inject != nil {
		raw = inject(raw)
	}
	tau, e := strictScalar(raw)
	if e != nil {
		if len(raw) != 32 {
			return out, errInvalid
		}
		return out, &DerivationError{Step: len(plan.Path), Kind: ErrInvalidOutputTweak}
	}
	copy(out.Tweak[:], raw)
	q := p.Add(tau.ActOnBase()).(*curve.Secp256k1Point)
	if q.IsIdentity() {
		return out, &DerivationError{Step: len(plan.Path), Kind: ErrInvalidOutputTweak}
	}
	out.OutputOdd = !q.HasEvenY()
	copy(out.Key[:], q.XBytes())
	// Independent protocol-level check; the two libraries may share curve arithmetic.
	if inject == nil {
		pk, e := schnorr.ParsePubKey(p.XBytes())
		if e != nil {
			return out, e
		}
		expected := txscript.ComputeTaprootKeyNoScript(pk)
		if !bytes.Equal(schnorr.SerializePubKey(expected), out.Key[:]) {
			return out, errors.New("output mismatch")
		}
	}
	addr, e := btcutil.NewAddressTaproot(out.Key[:], &chaincfg.RegressionNetParams)
	if e != nil {
		return out, e
	}
	out.Address = addr.EncodeAddress()
	out.Script, e = txscript.PayToAddrScript(addr)
	return out, e
}

// PrepareLocalSigner validates the entire public plan before deriving exactly
// one local share. No caller-supplied offsets or parity flags are trusted.
func PrepareLocalSigner(cfg *frost.Config, plan DerivationPlan, out OutputPlan) (*frost.TaprootConfig, error) {
	if cfg == nil || cfg.PrivateShare == nil || cfg.PublicKey == nil || cfg.VerificationShares == nil || len(cfg.VerificationShares.Points) < 2 || len(cfg.VerificationShares.Points) > 4 || cfg.Threshold < 1 || cfg.Threshold >= len(cfg.VerificationShares.Points) || !bytes.Equal(cfg.ChainKey, plan.Root.ChainCode[:]) {
		return nil, errInvalid
	}
	root, e := strictPoint(plan.Root.Point[:])
	if e != nil {
		return nil, e
	}
	if v, ok := cfg.PrivateShare.(*curve.Secp256k1Scalar); !ok || v == nil {
		return nil, errInvalid
	}
	if v, ok := cfg.PublicKey.(*curve.Secp256k1Point); !ok || v == nil {
		return nil, errInvalid
	}
	if !pointCopy(cfg.PublicKey).Equal(root) || cfg.PrivateShare.IsZero() {
		return nil, errInvalid
	}
	for id, p := range cfg.VerificationShares.Points {
		v, ok := p.(*curve.Secp256k1Point)
		if len(id) == 0 || len(id) > 32 || !ok || v == nil || v.IsIdentity() {
			return nil, errInvalid
		}
	}
	if cfg.VerificationShares.Points[cfg.ID] == nil || !cfg.PrivateShare.ActOnBase().Equal(pointCopy(cfg.VerificationShares.Points[cfg.ID])) {
		return nil, errInvalid
	}
	expected, e := DerivePath(plan.Root, plan.Path)
	if e != nil {
		return nil, e
	}
	if len(expected.Steps) != len(plan.Steps) || expected.Leaf != plan.Leaf {
		return nil, errInvalid
	}
	for i := range expected.Steps {
		if expected.Steps[i] != plan.Steps[i] {
			return nil, errInvalid
		}
	}
	output, e := BuildOutput(expected)
	if e != nil {
		return nil, e
	}
	if output.Key != out.Key || output.Tweak != out.Tweak || output.InternalOdd != out.InternalOdd || output.OutputOdd != out.OutputOdd || output.Address != out.Address || !bytes.Equal(output.Script, out.Script) {
		return nil, errInvalid
	}
	return prepareValidatedLocal(cfg, plan, output)
}

// prepareValidatedSigners is the arithmetic core after public-plan validation.
// Tests exercise rare public boundaries here; the CLI has no injection route.
func prepareValidatedLocal(cfg *frost.Config, plan DerivationPlan, out OutputPlan) (*frost.TaprootConfig, error) {
	tau, e := strictScalar(out.Tweak[:])
	if e != nil {
		return nil, e
	}
	c := cloneConfig(cfg)
	for _, step := range plan.Steps {
		u, parseErr := strictScalar(step.Offset[:])
		if parseErr != nil {
			return nil, parseErr
		}
		c, e = c.Derive(u, bytes.Clone(step.ChainCode[:]))
		if e != nil {
			return nil, e
		}
	}
	leaf, _ := pointCopy(c.PublicKey).MarshalBinary()
	if !bytes.Equal(leaf, plan.Leaf.Point[:]) || !bytes.Equal(c.ChainKey, plan.Leaf.ChainCode[:]) {
		return nil, errInvalid
	}
	q := pointCopy(c.PublicKey)
	if out.InternalOdd {
		q = q.Negate()
	}
	q = q.Add(tau.ActOnBase())
	if out.OutputOdd {
		q = q.Negate()
	}
	expected, err := group.LiftX(out.Key[:])
	if err != nil || !q.Equal(expected) {
		return nil, errInvalid
	}
	s := scalarCopy(c.PrivateShare)
	if out.InternalOdd {
		s.Negate()
	}
	s.Add(tau)
	if out.OutputOdd {
		s.Negate()
	}
	pub := map[party.ID]*curve.Secp256k1Point{}
	for j, v := range c.VerificationShares.Points {
		y := pointCopy(v)
		if out.InternalOdd {
			y = y.Negate()
		}
		y = y.Add(tau.ActOnBase())
		if out.OutputOdd {
			y = y.Negate()
		}
		pub[j] = y.(*curve.Secp256k1Point)
	}
	if !s.ActOnBase().Equal(pointCopy(pub[c.ID])) {
		return nil, errInvalid
	}
	return &frost.TaprootConfig{ID: c.ID, Threshold: c.Threshold, PrivateShare: s.(*curve.Secp256k1Scalar), PublicKey: bytes.Clone(out.Key[:]), ChainKey: bytes.Clone(plan.Leaf.ChainCode[:]), VerificationShares: pub}, nil
}
