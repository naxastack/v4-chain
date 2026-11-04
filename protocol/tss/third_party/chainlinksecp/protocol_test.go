package secp256k1

// Message routing follows Kyber v3.1.0 share/dkg/pedersen/dkg_test.go:
// fullExchange and TestDKGResharingPartialNewNodes. This is an in-process
// compatibility test, not independent-worker validation. No root recovery.
import (
	"crypto/rand"
	"encoding/binary"
	"go.dedis.ch/kyber/v3"
	"go.dedis.ch/kyber/v3/share"
	dkg "go.dedis.ch/kyber/v3/share/dkg/pedersen"
	vss "go.dedis.ch/kyber/v3/share/vss/pedersen"
	"testing"
)

type protocolParty struct {
	name      string
	auth      kyber.Scalar
	pub       kyber.Point
	result    *dkg.DistKeyShare
	handler   *dkg.DistKeyGenerator
	nextIndex int
}

// Test-only stream fixing the first two polynomial coefficients; later entropy
// is real. This deliberately constructs public coefficient cancellation and
// must never be used for a wallet or real key ceremony.
type coefficientPrefix struct{ values []uint64 }

func (p *coefficientPrefix) XORKeyStream(dst, src []byte) {
	if len(dst) == 32 && len(p.values) > 0 {
		clear(dst)
		binary.BigEndian.PutUint64(dst[24:], p.values[0])
		p.values = p.values[1:]
		return
	}
	if _, err := rand.Read(dst); err != nil {
		panic(err)
	}
}

func TestProtocolReshareMiddleCoefficientCancellation(t *testing.T) {
	s := NewBlakeKeccackSecp256k1()
	ps := initial(t, s)
	root := ps[0].result.Commits[0].Clone()
	oldCoeffs := ps[0].result.Commits
	for i, p := range ps {
		localSuite := NewBlakeKeccackSecp256k1()
		x := uint64(i + 1)
		// Interpolate coefficient values x and x*x+1 at zero: 0 and 1.
		localSuite.r = &coefficientPrefix{values: []uint64{x, x*x + 1}}
		var err error
		p.nextIndex = i
		p.handler, err = dkg.NewDistKeyHandler(&dkg.Config{Suite: localSuite, Longterm: p.auth, OldNodes: publics(ps), NewNodes: publics(ps), Share: p.result, PublicCoeffs: oldCoeffs, OldThreshold: 2, Threshold: 3})
		if err != nil {
			t.Fatal(err)
		}
	}
	exchange(t, ps, ps, ps)
	for _, p := range ps {
		r, err := p.handler.DistKeyShare()
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Commits) != 3 || !r.Commits[0].Equal(root) || !r.Commits[1].Equal(s.Point().Null()) || r.Commits[2].Equal(s.Point().Null()) {
			t.Fatal("expected zero middle coefficient with unchanged nonzero root and nonzero leading coefficient")
		}
		if !share.NewPubPoly(s, nil, r.Commits).Check(r.Share) {
			t.Fatal("local share mismatch")
		}
		raw, err := r.Commits[1].MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		decoded := s.Point()
		if err := decoded.UnmarshalBinary(raw); err != nil || !decoded.Equal(s.Point().Null()) {
			t.Fatal("canceled coefficient cannot cross public-result boundary")
		}
	}
	t.Log("actual 2-of-3 to 3-of-3 reshare produced a valid identity middle coefficient; root preserved and all local shares verified")
}

func freshParty(s *SuiteSecp256k1, name string) *protocolParty {
	a := s.Scalar().Pick(s.RandomStream())
	return &protocolParty{name: name, auth: a, pub: s.Point().Mul(a, nil), nextIndex: -1}
}
func publics(p []*protocolParty) []kyber.Point {
	r := make([]kyber.Point, len(p))
	for i, v := range p {
		r[i] = v.pub
	}
	return r
}
func exchange(t *testing.T, dealers, receivers, union []*protocolParty) {
	t.Helper()
	var responses []*dkg.Response
	for _, p := range dealers {
		deals, err := p.handler.Deals()
		if err != nil {
			t.Fatalf("Deals %s: %v", p.name, err)
		}
		for i, deal := range deals {
			response, err := receivers[i].handler.ProcessDeal(deal)
			if err != nil {
				t.Fatalf("ProcessDeal %s: %v", receivers[i].name, err)
			}
			if response == nil || response.Response.Status != vss.StatusApproval {
				t.Fatal("unexpected complaint")
			}
			responses = append(responses, response)
		}
	}
	for _, resp := range responses {
		for _, p := range union {
			if p.nextIndex >= 0 && uint32(p.nextIndex) == resp.Response.Index {
				continue
			}
			j, err := p.handler.ProcessResponse(resp)
			if err != nil || j != nil {
				t.Fatalf("ProcessResponse %s: err=%v justification=%t", p.name, err, j != nil)
			}
		}
	}
}
func initial(t *testing.T, s *SuiteSecp256k1) []*protocolParty {
	t.Helper()
	ps := []*protocolParty{freshParty(s, "A"), freshParty(s, "B"), freshParty(s, "C")}
	for i, p := range ps {
		var err error
		p.nextIndex = i
		p.handler, err = dkg.NewDistKeyGenerator(s, p.auth, publics(ps), 2)
		if err != nil {
			t.Fatal(err)
		}
	}
	exchange(t, ps, ps, ps)
	for _, p := range ps {
		var err error
		p.result, err = p.handler.DistKeyShare()
		if err != nil {
			t.Fatal(err)
		}
	}
	return ps
}
func reshareProtocol(t *testing.T, s *SuiteSecp256k1, old, next []*protocolParty, newT int) {
	t.Helper()
	oldT := len(old[0].result.Commits)
	root := old[0].result.Commits[0].Clone()
	union := append([]*protocolParty(nil), old...)
	for _, p := range old {
		p.nextIndex = -1
	}
	for i, p := range next {
		p.nextIndex = i
		found := false
		for _, o := range old {
			if o == p {
				found = true
			}
		}
		if !found {
			union = append(union, p)
		}
	}
	for _, p := range union {
		cfg := &dkg.Config{Suite: s, Longterm: p.auth, OldNodes: publics(old), NewNodes: publics(next), Threshold: newT, OldThreshold: oldT, PublicCoeffs: old[0].result.Commits}
		for _, o := range old {
			if o == p {
				cfg.Share = o.result
			}
		}
		var err error
		p.handler, err = dkg.NewDistKeyHandler(cfg)
		if err != nil {
			t.Fatalf("handler %s: %v", p.name, err)
		}
	}
	exchange(t, old, next, union)
	for i, p := range next {
		r, err := p.handler.DistKeyShare()
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Commits) != newT || !r.Commits[0].Equal(root) || r.Share.I != i {
			t.Fatal("root/threshold/index mismatch")
		}
		if !share.NewPubPoly(s, nil, r.Commits).Check(r.Share) {
			t.Fatal("local public share mismatch")
		}
		for _, c := range r.Commits {
			if _, err := c.MarshalBinary(); err != nil {
				t.Fatalf("output commitment encoding: %v", err)
			}
		}
		p.result = r
	}
	t.Logf("maintenance completed old_n=%d old_t=%d new_n=%d new_t=%d root preserved, local shares verified", len(old), oldT, len(next), newT)
}
func TestProtocolNormalReshareMatrix(t *testing.T) {
	for _, scenario := range []string{"replace", "all-new", "grow-shrink", "threshold-up-down"} {
		t.Run(scenario, func(t *testing.T) {
			s := NewBlakeKeccackSecp256k1()
			old := initial(t, s)
			switch scenario {
			case "replace":
				reshareProtocol(t, s, old, []*protocolParty{old[0], old[1], freshParty(s, "D")}, 2)
			case "all-new":
				reshareProtocol(t, s, old, []*protocolParty{freshParty(s, "D"), freshParty(s, "E"), freshParty(s, "F")}, 2)
			case "grow-shrink":
				next := append(append([]*protocolParty(nil), old...), freshParty(s, "D"))
				reshareProtocol(t, s, old, next, 3)
				reshareProtocol(t, s, next, next[:3], 2)
			case "threshold-up-down":
				reshareProtocol(t, s, old, old, 3)
				reshareProtocol(t, s, old, old, 2)
			}
		})
	}
}

func TestProtocolZeroOldShareCanEmitDealsInGenericSuite(t *testing.T) {
	s := NewBlakeKeccackSecp256k1()
	old := []*protocolParty{freshParty(s, "A"), freshParty(s, "B"), freshParty(s, "C")}
	// Public synthetic f(x)=1-x has a nonzero root and a valid zero share at x=1.
	// This is not recovery of an actual wallet secret from shares.
	commits := []kyber.Point{s.Point().Base(), s.Point().Neg(s.Point().Base())}
	local := &dkg.DistKeyShare{Commits: commits, Share: &share.PriShare{I: 0, V: s.Scalar().Zero()}}
	if !share.NewPubPoly(s, nil, commits).Check(local.Share) {
		t.Fatal("invalid synthetic share")
	}
	h, err := dkg.NewDistKeyHandler(&dkg.Config{Suite: s, Longterm: old[0].auth, OldNodes: publics(old), NewNodes: publics(old), Share: local, PublicCoeffs: commits, Threshold: 2, OldThreshold: 2})
	if err != nil {
		t.Fatalf("unexpected setup rejection: %v", err)
	}
	if _, err = h.Deals(); err != nil {
		t.Fatalf("generic suite must encode zero commitment: %v", err)
	}
	t.Log("generic suite can encode a valid zero old share; this does not admit it into T03 root state")
}

func TestProtocolIdentityArithmetic(t *testing.T) {
	s := NewBlakeKeccackSecp256k1()
	p := s.Point().Base()
	z := s.Point().Null()
	if !s.Point().Add(p, z).Equal(p) {
		t.Fatal("P+O != P")
	}
	if !s.Point().Sub(p, p).Equal(z) {
		t.Fatal("P-P != O")
	}
	if !s.Point().Mul(s.Scalar().Zero(), nil).Equal(z) {
		t.Fatal("0G != O")
	}
}

func TestProtocolZeroOldPublicCoefficientCanStayInternal(t *testing.T) {
	s := NewBlakeKeccackSecp256k1()
	old := []*protocolParty{freshParty(s, "A"), freshParty(s, "B"), freshParty(s, "C")}
	// Public synthetic f(x)=1+x*x: nonzero root/shares, zero middle coefficient.
	poly := share.CoefficientsToPriPoly(s, []kyber.Scalar{s.Scalar().One(), s.Scalar().Zero(), s.Scalar().One()})
	_, commits := poly.Commit(nil).Info()
	if !commits[1].Equal(s.Point().Null()) {
		t.Fatal("expected identity coefficient")
	}
	for i, p := range old {
		p.result = &dkg.DistKeyShare{Commits: commits, Share: poly.Eval(i)}
	}
	reshareProtocol(t, s, old, old, 2)
	t.Log("identity in OLD public polynomial was used locally, not encoded by the VSS wire path")
}
