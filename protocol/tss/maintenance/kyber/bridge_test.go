package kyber

import (
	"bytes"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/math/polynomial"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
	api "go.dedis.ch/kyber/v3"
	"go.dedis.ch/kyber/v3/share"
	dkg "go.dedis.ch/kyber/v3/share/dkg/pedersen"
	"testing"
)

// Synthetic test-only distributed configurations. This helper is never an
// application dealer and must not become the network worker's bootstrap path.
func bridgeFixture(t *testing.T) (PublicContext, []*frost.Config) {
	t.Helper()
	g := curve.Secp256k1{}
	secret := g.NewScalar()
	var b [32]byte
	b[31] = 17
	if err := secret.UnmarshalBinary(b[:]); err != nil {
		t.Fatal(err)
	}
	poly := polynomial.NewPolynomial(g, 1, secret)
	ctx := PublicContext{Epoch: 1, Required: 2, ChainCode: [32]byte{9}}
	root, _ := secret.ActOnBase().MarshalBinary()
	copy(ctx.RootPoint[:], root)
	points := map[party.ID]curve.Point{}
	shares := map[party.ID]curve.Scalar{}
	for slot := uint16(1); slot <= 3; slot++ {
		id, _ := manifest.SDKPartyID(slot)
		p := party.ID(string(id[:]))
		shares[p] = poly.Evaluate(p.Scalar(g))
		points[p] = shares[p].ActOnBase()
		raw, _ := points[p].MarshalBinary()
		v := adapter.PublicPoint{Slot: slot}
		copy(v.Point[:], raw)
		ctx.Shares = append(ctx.Shares, v)
	}
	var configs []*frost.Config
	for slot := uint16(1); slot <= 3; slot++ {
		id, _ := manifest.SDKPartyID(slot)
		p := party.ID(string(id[:]))
		configs = append(configs, &frost.Config{ID: p, Threshold: 1, PrivateShare: shares[p], PublicKey: secret.ActOnBase(), ChainKey: bytes.Clone(ctx.ChainCode[:]), VerificationShares: party.NewPointMap(points)})
	}
	return ctx, configs
}

func TestBridgeLocalRoundTripAndDegree(t *testing.T) {
	ctx, configs := bridgeFixture(t)
	coeffs, err := ctx.Coefficients()
	if err != nil {
		t.Fatal(err)
	}
	if len(coeffs) != 2 {
		t.Fatal("threshold/degree conversion")
	}
	for i, cfg := range configs {
		local, err := ImportLocal(ctx, uint16(i+1), cfg)
		if err != nil {
			t.Fatal(err)
		}
		result := &dkg.DistKeyShare{Commits: coeffs, Share: local}
		got, public, err := ExportLocal(ctx, result, 3, 2, uint16(i+1))
		if err != nil {
			t.Fatal(err)
		}
		a, _ := cfg.PrivateShare.MarshalBinary()
		b, _ := got.PrivateShare.MarshalBinary()
		if !bytes.Equal(a, b) || got.Threshold != 1 || public.Epoch != 2 || public.RootPoint != ctx.RootPoint || public.ChainCode != ctx.ChainCode {
			t.Fatal("bridge changed root/share/chain/epoch")
		}
	}
}
func TestBridgeRejectsMismatchAndWrongThreshold(t *testing.T) {
	ctx, configs := bridgeFixture(t)
	broken := ctx
	broken.Shares = append([]adapter.PublicPoint(nil), ctx.Shares...)
	broken.Shares[2].Point = broken.Shares[1].Point
	if _, err := broken.Coefficients(); err == nil {
		t.Fatal("inconsistent verification polynomial accepted")
	}
	broken = ctx
	broken.Required = 3
	if _, err := broken.Coefficients(); err == nil {
		t.Fatal("degree below required threshold accepted")
	}
	bad := *configs[0]
	bad.ID = configs[1].ID
	if _, err := ImportLocal(ctx, 1, &bad); err == nil {
		t.Fatal("wrong numeric slot accepted")
	}
	bad = *configs[0]
	bad.ChainKey = make([]byte, 32)
	if _, err := ImportLocal(ctx, 1, &bad); err == nil {
		t.Fatal("wrong chain code accepted")
	}
	bad = *configs[0]
	bad.PrivateShare = curve.Secp256k1{}.NewScalar()
	if _, err := ImportLocal(ctx, 1, &bad); err == nil {
		t.Fatal("wrong local share accepted")
	}
	coeffs, err := ctx.Coefficients()
	if err != nil {
		t.Fatal(err)
	}
	local, err := ImportLocal(ctx, 1, configs[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ExportLocal(ctx, &dkg.DistKeyShare{Commits: coeffs, Share: local}, 3, 3, 1); err == nil {
		t.Fatal("wrong new coefficient count accepted")
	}
}
func TestBridgeSupportsInternalIdentityCoefficient(t *testing.T) {
	ctx, _ := bridgeFixture(t)
	s := NewSuite()
	poly := share.CoefficientsToPriPoly(s, []api.Scalar{s.Scalar().SetInt64(17), s.Scalar().Zero(), s.Scalar().One()})
	_, commits := poly.Commit(nil).Info()
	root, err := EncodePoint(commits[0], false)
	if err != nil {
		t.Fatal(err)
	}
	ctx.RootPoint = root
	got, public, err := ExportLocal(ctx, &dkg.DistKeyShare{Commits: commits, Share: poly.Eval(0)}, 3, 3, 1)
	if err != nil || got == nil || public.Required != 3 {
		t.Fatalf("valid internal identity rejected: %v", err)
	}
	if _, err := EncodePoint(s.Point().Null(), false); err == nil {
		t.Fatal("identity root accepted")
	}
	if raw, err := EncodePoint(s.Point().Null(), true); err != nil || raw != ([33]byte{}) {
		t.Fatal("identity coefficient representation")
	}
}
