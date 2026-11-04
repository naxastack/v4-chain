package repair

import (
	"testing"

	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
)

func value(n byte) curve.Scalar {
	b := make([]byte, 32)
	b[31] = n
	s := g.NewScalar()
	if s.UnmarshalBinary(b) != nil {
		panic("test scalar")
	}
	return s
}
func TestRTS(t *testing.T) {
	p := Plan{Helpers: []party.ID{"A", "B"}, Target: "D", Required: 2, Binding: [32]byte{1}}
	coef, e := LagrangeAt(p.Helpers, p.Target)
	if e != nil {
		t.Fatal(e)
	}
	// IDs A=65, B=66, D=68: coefficients -2 and 3.
	if !coef["A"].Equal(value(2).Negate()) || !coef["B"].Equal(value(3)) {
		t.Fatal("wrong target coefficients")
	}
	inbox := map[party.ID][]DeltaPacket{}
	for _, id := range p.Helpers {
		share := cp(id.Scalar(g)).Mul(value(3)).Add(value(5))
		packets, e := Part1(p, id, share)
		if e != nil {
			t.Fatal(e)
		}
		sum := g.NewScalar()
		for _, d := range packets {
			sum.Add(d.value)
			inbox[d.To] = append(inbox[d.To], d)
		}
		if !sum.Equal(cp(coef[id]).Mul(share)) {
			t.Fatal("row sum")
		}
	}
	ss := []SigmaPacket{}
	for _, id := range p.Helpers {
		s, e := Part2(p, id, inbox[id])
		if e != nil {
			t.Fatal(e)
		}
		ss = append(ss, s)
	}
	expected := cp(p.Target.Scalar(g)).Mul(value(3)).Add(value(5))
	got, e := Part3(p, ss, expected.ActOnBase())
	if e != nil || !got.Equal(expected) {
		t.Fatal("repair failed")
	}
	for _, bad := range [][]DeltaPacket{inbox["A"][:1], {inbox["A"][0], inbox["A"][0]}} {
		if _, e := Part2(p, "A", bad); e == nil {
			t.Fatal("bad sender set accepted")
		}
	}
	bad := append([]SigmaPacket(nil), ss...)
	bad[0].Binding[0] ^= 1
	if _, e := Part3(p, bad, expected.ActOnBase()); e == nil {
		t.Fatal("wrong binding accepted")
	}
	bad = append([]SigmaPacket(nil), ss...)
	bad[0].value = cp(bad[0].value).Add(value(1))
	if _, e := Part3(p, bad, expected.ActOnBase()); e == nil {
		t.Fatal("tamper accepted")
	}
	if _, e := Part3(p, ss[:1], expected.ActOnBase()); e == nil {
		t.Fatal("missing sigma accepted")
	}
	bad = append([]SigmaPacket(nil), ss...)
	bad[0].Target = "E"
	if _, e := Part3(p, bad, expected.ActOnBase()); e == nil {
		t.Fatal("wrong target accepted")
	}
	wrong := append([]DeltaPacket(nil), inbox["A"]...)
	wrong[0].To = "B"
	if _, e := Part2(p, "A", wrong); e == nil {
		t.Fatal("wrong recipient accepted")
	}
	wrong = append([]DeltaPacket(nil), inbox["A"]...)
	wrong[0].value = cp(wrong[0].value).Add(value(1))
	sigma, e := Part2(p, "A", wrong)
	if e != nil {
		t.Fatal(e)
	}
	bad = append([]SigmaPacket(nil), ss...)
	bad[0] = sigma
	if _, e := Part3(p, bad, expected.ActOnBase()); e == nil {
		t.Fatal("bad delta accepted at final validation")
	}
	changed := p
	changed.Required = 3
	if _, e := Part1(changed, "A", value(1)); e == nil {
		t.Fatal("threshold change accepted")
	}
	for _, target := range []party.ID{"", "\x00", "A"} {
		if _, e := LagrangeAt(p.Helpers, target); e == nil {
			t.Fatal("invalid target accepted")
		}
	}
	if _, e := LagrangeAt([]party.ID{"A", "A"}, "D"); e == nil {
		t.Fatal("duplicate helpers accepted")
	}
}
