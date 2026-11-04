package vss

import (
	"errors"
	"go.dedis.ch/kyber/v3"
	"go.dedis.ch/kyber/v3/group/edwards25519"
	"io"
	"testing"
)

type naxaBadEncodingPoint struct{ kyber.Point }

func (naxaBadEncodingPoint) MarshalTo(io.Writer) (int, error) { return 0, io.ErrUnexpectedEOF }
func TestNaxaSessionIDPropagatesEncodingError(t *testing.T) {
	s := edwards25519.NewBlakeSHA256Ed25519()
	p := s.Point().Base()
	bad := naxaBadEncodingPoint{p}
	for _, tc := range []struct {
		name          string
		dealer        kyber.Point
		peers, coeffs []kyber.Point
	}{
		{"dealer", bad, []kyber.Point{p, p}, []kyber.Point{p, p}},
		{"verifier", p, []kyber.Point{p, bad}, []kyber.Point{p, p}},
		{"commitment", p, []kyber.Point{p, p}, []kyber.Point{p, bad}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := sessionID(s, tc.dealer, tc.peers, tc.coeffs, 2); !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Fatal("encoding error discarded")
			}
		})
	}
}
func TestNaxaSessionIDBindsZeroCommitmentPosition(t *testing.T) {
	s := edwards25519.NewBlakeSHA256Ed25519()
	p := s.Point().Base()
	o := s.Point().Null()
	peers := []kyber.Point{p, p}
	a, err := sessionID(s, p, peers, []kyber.Point{o, p}, 2)
	if err != nil {
		t.Fatal(err)
	}
	b, err := sessionID(s, p, peers, []kyber.Point{p, o}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if string(a) == string(b) {
		t.Fatal("zero commitment position not bound")
	}
}
