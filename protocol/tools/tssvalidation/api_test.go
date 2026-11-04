package tssvalidation

import (
	"testing"

	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/btcsuite/btcd/txscript"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/math/polynomial"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
)

// TestPublicAPISurface establishes compilation only, not protocol conformance.
func TestPublicAPISurface(t *testing.T) {
	g := curve.Secp256k1{}
	p := polynomial.NewPolynomial(g, 1, g.NewScalar())
	s := p.Evaluate(party.ID("A").Scalar(g))
	if s == nil {
		t.Fatal("missing scalar")
	}
	_ = frost.Refresh
	_ = frost.SignTaproot
	_ = protocol.NewMultiHandler
	_ = schnorr.ParseSignature
	_ = txscript.CalcTaprootSignatureHash
}
