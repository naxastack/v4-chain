package secp256k1

import (
	"go.dedis.ch/kyber/v3"
	"go.dedis.ch/kyber/v3/share"
	pedersen "go.dedis.ch/kyber/v3/share/vss/pedersen"
	"testing"
)

func TestBasePointRoundTrip(t *testing.T) {
	s := NewBlakeKeccackSecp256k1()
	p := s.Point().Base()
	raw, err := p.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	q := s.Point()
	if err := q.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	if !q.Equal(p) {
		t.Fatal("point changed")
	}
}

// The maintenance admission contract requires legitimate zero commitments to
// survive wire encoding. Do not fix this test by silently discarding the point.
func TestIdentityCommitmentRoundTrip(t *testing.T) {
	s := NewBlakeKeccackSecp256k1()
	p := s.Point().Null()
	raw, err := p.MarshalBinary()
	if err != nil {
		t.Fatalf("identity commitment cannot be encoded: %v", err)
	}
	q := s.Point()
	if err := q.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	if !q.Equal(p) {
		t.Fatal("identity changed")
	}
}

func TestZeroConstantPolynomialCommitmentRoundTrip(t *testing.T) {
	s := NewBlakeKeccackSecp256k1()
	poly := share.NewPriPoly(s, 2, s.Scalar().Zero(), s.RandomStream())
	_, commits := poly.Commit(nil).Info()
	if !commits[0].Equal(s.Point().Null()) {
		t.Fatal("expected zero constant")
	}
	for i, p := range commits {
		raw, err := p.MarshalBinary()
		if err != nil {
			t.Fatalf("commitment %d cannot cross network: %v", i, err)
		}
		q := s.Point()
		if err := q.UnmarshalBinary(raw); err != nil {
			t.Fatal(err)
		}
		if !q.Equal(p) {
			t.Fatal("commitment changed")
		}
	}
}

func TestVSSZeroSecretDealer(t *testing.T) {
	s := NewBlakeKeccackSecp256k1()
	long := s.Scalar().SetInt64(7)
	peers := []kyber.Point{s.Point().Mul(long, nil), s.Point().Mul(s.Scalar().SetInt64(11), nil)}
	if _, err := pedersen.NewDealer(s, long, s.Scalar().Zero(), peers, 2); err != nil {
		t.Fatalf("legitimate zero-secret VSS cannot initialize: %v", err)
	}
}

func TestVSSZeroSecretEncryptedDeal(t *testing.T) {
	s := NewBlakeKeccackSecp256k1()
	long := s.Scalar().SetInt64(7)
	peers := []kyber.Point{s.Point().Mul(long, nil), s.Point().Mul(s.Scalar().SetInt64(11), nil)}
	dealer, err := pedersen.NewDealer(s, long, s.Scalar().Zero(), peers, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dealer.EncryptedDeal(0); err != nil {
		t.Fatalf("zero-secret VSS cannot emit encrypted deal: %v", err)
	}
}
