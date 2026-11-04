package repair

import (
	"encoding/json"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"strings"
	"testing"
)

func TestMContractMatrix(t *testing.T) {
	for _, helpers := range [][]party.ID{{"A", "B"}, {"A", "B", "C"}} {
		p := Plan{Helpers: helpers, Target: "D", Required: 2, Binding: [32]byte{1}}
		inbox := map[party.ID][]DeltaPacket{}
		for _, id := range helpers {
			share := cp(id.Scalar(g)).Mul(value(3)).Add(value(5))
			packets, e := Part1(p, id, share)
			if e != nil {
				t.Fatal(e)
			}
			for _, d := range packets {
				inbox[d.To] = append(inbox[d.To], d)
				raw, e := json.Marshal(d)
				if e != nil || strings.Contains(string(raw), "value") {
					t.Fatal("delta exposure")
				}
			}
		}
		sigmas := []SigmaPacket{}
		for _, id := range helpers {
			s, e := Part2(p, id, inbox[id])
			if e != nil {
				t.Fatal(e)
			}
			sigmas = append(sigmas, s)
		}
		point := cp(p.Target.Scalar(g)).Mul(value(3)).Add(value(5)).ActOnBase()
		if _, e := Part3(p, sigmas, point); e != nil {
			t.Fatal(e)
		}
		for _, bad := range [][]SigmaPacket{sigmas[:1], append(append([]SigmaPacket(nil), sigmas[:len(sigmas)-1]...), sigmas[0])} {
			if _, e := Part3(p, bad, point); e == nil {
				t.Fatal("missing/duplicate sigma accepted")
			}
		}
		for _, change := range []func(*Plan){func(q *Plan) { q.Binding[1] ^= 1 }, func(q *Plan) { q.Target = "E" }, func(q *Plan) { q.Helpers = []party.ID{"A", "Z"} }, func(q *Plan) { q.Required = 3 }} {
			q := p
			change(&q)
			if _, e := Part2(q, "A", inbox["A"]); e == nil {
				t.Fatal("cross-run/epoch/role binding accepted")
			}
			if _, e := Part3(q, sigmas, point); e == nil {
				t.Fatal("cross-plan sigma accepted")
			}
		}
		if _, e := Part3(p, sigmas, value(1).ActOnBase()); e == nil {
			t.Fatal("wrong public point accepted")
		}
		if _, e := Part3(p, sigmas, nil); e == nil {
			t.Fatal("nil public point accepted")
		}
		bad := append([]SigmaPacket(nil), sigmas...)
		bad[0].From = "Z"
		if _, e := Part3(p, bad, point); e == nil {
			t.Fatal("unknown helper accepted")
		}
		bad = append([]SigmaPacket(nil), sigmas...)
		bad[0].value = nil
		if _, e := Part3(p, bad, point); e == nil {
			t.Fatal("nil contribution accepted")
		}
	}
	for _, ids := range [][]party.ID{{"A"}, {"A", "\x00A"}, {"\x00", "B"}} {
		if _, e := LagrangeAt(ids, "D"); e == nil {
			t.Fatal("invalid helper quorum accepted")
		}
	}
}
