package secp256k1

import (
	"bytes"
	"crypto/cipher"
	"crypto/sha512"
	"errors"
	"io"
	"math/big"
	"testing"

	"go.dedis.ch/kyber/v3"
	vss "go.dedis.ch/kyber/v3/share/vss/pedersen"
	"go.dedis.ch/kyber/v3/sign/schnorr"
)

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

// Test-only fault injection below the rejection sampler; an all-zero stream
// would loop forever because Kyber random.Int intentionally excludes zero.
type zeroPickingScalar struct{ kyber.Scalar }

func (z zeroPickingScalar) Pick(cipher.Stream) kyber.Scalar { return z.Scalar.Zero() }

type zeroPickingSuite struct{ *SuiteSecp256k1 }

func (s zeroPickingSuite) Scalar() kyber.Scalar { return zeroPickingScalar{s.SuiteSecp256k1.Scalar()} }

func TestO33CanonicalAndStream(t *testing.T) {
	s := NewBlakeKeccackSecp256k1()
	p := s.Point().Null()
	raw, err := p.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, make([]byte, 33)) {
		t.Fatal("noncanonical identity")
	}
	var b bytes.Buffer
	if n, err := p.MarshalTo(&b); err != nil || n != 33 {
		t.Fatalf("stream: %d %v", n, err)
	}
	q := s.Point().Base()
	if n, err := q.UnmarshalFrom(&b); err != nil || n != 33 || !q.Equal(p) {
		t.Fatal("stream round trip")
	}
	if _, err := p.MarshalTo(shortWriter{}); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal("short write hidden")
	}
	finite := s.Point().Base()
	gold, err := finite.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if gold[32] != 0 || !bytes.Equal(gold[:32], s256.Gx.FillBytes(make([]byte, 32))) {
		t.Fatal("finite encoding changed")
	}
	for _, bad := range [][]byte{nil, make([]byte, 32), make([]byte, 34), append(make([]byte, 32), byte(2)), append(s256.P.FillBytes(make([]byte, 32)), byte(0))} {
		before, _ := finite.MarshalBinary()
		if err := finite.UnmarshalBinary(bad); err == nil {
			t.Fatal("invalid encoding accepted")
		}
		after, _ := finite.MarshalBinary()
		if !bytes.Equal(before, after) {
			t.Fatal("failed decode mutated receiver")
		}
	}
}

func TestScalarCanonicalRange(t *testing.T) {
	s := NewBlakeKeccackSecp256k1().Scalar().SetInt64(7)
	before, _ := s.MarshalBinary()
	for _, x := range []*big.Int{new(big.Int).Set(GroupOrder), new(big.Int).Add(GroupOrder, big.NewInt(1))} {
		if err := s.UnmarshalBinary(x.FillBytes(make([]byte, 32))); err == nil {
			t.Fatal("noncanonical scalar accepted")
		}
		after, _ := s.MarshalBinary()
		if !bytes.Equal(before, after) {
			t.Fatal("failed scalar decode mutated receiver")
		}
	}
	reduced, _ := s.SetBytes(GroupOrder.Bytes()).MarshalBinary()
	if !bytes.Equal(reduced, make([]byte, 32)) {
		t.Fatal("SetBytes reduction semantics changed")
	}
}

func TestVSSZeroSecretReceivesAndVerifies(t *testing.T) {
	s := NewBlakeKeccackSecp256k1()
	dealerAuth := s.Scalar().SetInt64(7)
	receiver := s.Scalar().SetInt64(11)
	peers := []kyber.Point{s.Point().Mul(dealerAuth, nil), s.Point().Mul(receiver, nil)}
	dealer, err := vss.NewDealer(s, dealerAuth, s.Scalar().Zero(), peers, 2)
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := dealer.EncryptedDeal(1)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := vss.NewVerifier(s, receiver, peers[0], peers)
	if err != nil {
		t.Fatal(err)
	}
	response, err := verifier.ProcessEncryptedDeal(encrypted)
	if err != nil || response == nil || response.Status != vss.StatusApproval {
		t.Fatalf("zero commitment verification: %v", err)
	}
	commits := verifier.Commits()
	if len(commits) != 2 || !commits[0].Equal(s.Point().Null()) {
		t.Fatal("identity commitment lost")
	}
}

func TestIdentityAuthenticationMustReject(t *testing.T) {
	s := NewBlakeKeccackSecp256k1()
	msg := []byte("public guard test")
	if _, err := schnorr.Sign(s, s.Scalar().Zero(), msg); err == nil {
		t.Fatal("zero authentication secret accepted")
	}
	// A zero public key makes R=G,S=1 satisfy the verification equation for any
	// message. This is synthetic public material, not a real nonce or key share.
	r, _ := s.Point().Base().MarshalBinary()
	one, _ := s.Scalar().One().MarshalBinary()
	if err := schnorr.Verify(s, s.Point().Null(), msg, append(r, one...)); err == nil {
		t.Fatal("identity public key accepted")
	}
}

func TestZeroAuthenticationNonceMustAbort(t *testing.T) {
	s := zeroPickingSuite{NewBlakeKeccackSecp256k1()}
	if _, err := schnorr.Sign(s, s.Scalar().SetInt64(7), []byte("public test")); err == nil {
		t.Fatal("zero authentication nonce accepted")
	}
}

func TestSchnorrIdentityPublicKeyForgeryRejected(t *testing.T) {
	s := NewBlakeKeccackSecp256k1()
	r, _ := s.Point().Base().MarshalBinary()
	one, _ := s.Scalar().One().MarshalBinary()
	if err := schnorr.Verify(s, s.Point().Null(), []byte("public test"), append(r, one...)); err == nil {
		t.Fatal("identity public-key forgery accepted")
	}
}

func TestSchnorrIdentityNoncePointRejected(t *testing.T) {
	s := NewBlakeKeccackSecp256k1()
	secret := s.Scalar().SetInt64(7)
	pub := s.Point().Mul(secret, nil)
	publicBytes, _ := pub.MarshalBinary()
	msg := []byte("public boundary test")
	h := sha512.New()
	h.Write(make([]byte, 33))
	h.Write(publicBytes)
	h.Write(msg)
	challenge := s.Scalar().SetBytes(h.Sum(nil))
	response := s.Scalar().Mul(secret, challenge)
	responseBytes, _ := response.MarshalBinary()
	if err := schnorr.Verify(s, pub, msg, append(make([]byte, 33), responseBytes...)); err == nil {
		t.Fatal("identity nonce point accepted")
	}
}

func TestVSSIdentityKeysAndDHMustReject(t *testing.T) {
	s := NewBlakeKeccackSecp256k1()
	a := s.Scalar().SetInt64(7)
	b := s.Scalar().SetInt64(11)
	ap := s.Point().Mul(a, nil)
	bp := s.Point().Mul(b, nil)
	peers := []kyber.Point{ap, bp}
	if _, err := vss.NewDealer(s, a, s.Scalar().One(), []kyber.Point{ap, s.Point().Null()}, 2); err == nil {
		t.Fatal("identity verifier accepted")
	}
	if _, err := vss.NewVerifier(s, b, s.Point().Null(), peers); err == nil {
		t.Fatal("identity dealer accepted")
	}
	d, err := vss.NewDealer(s, a, s.Scalar().One(), peers, 2)
	if err != nil {
		t.Fatal(err)
	}
	e, err := d.EncryptedDeal(1)
	if err != nil {
		t.Fatal(err)
	}
	e.DHKey = make([]byte, 33)
	e.Signature, err = schnorr.Sign(s, a, e.DHKey)
	if err != nil {
		t.Fatal(err)
	}
	v, err := vss.NewVerifier(s, b, ap, peers)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.ProcessEncryptedDeal(e); err == nil {
		t.Fatal("identity DH accepted")
	}
	broken := zeroPickingSuite{NewBlakeKeccackSecp256k1()}
	brokenDealer, err := vss.NewDealer(broken, a, s.Scalar().One(), peers, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := brokenDealer.EncryptedDeal(1); err == nil {
		t.Fatal("zero ephemeral DH accepted")
	}
}

func FuzzO33CanonicalDecode(f *testing.F) {
	f.Add(make([]byte, 33))
	base, _ := NewBlakeKeccackSecp256k1().Point().Base().MarshalBinary()
	f.Add(base)
	f.Add([]byte{0, 1, 2})
	f.Fuzz(func(t *testing.T, raw []byte) {
		p := NewBlakeKeccackSecp256k1().Point().Base()
		before, _ := p.MarshalBinary()
		if err := p.UnmarshalBinary(raw); err != nil {
			after, _ := p.MarshalBinary()
			if !bytes.Equal(before, after) {
				t.Fatal("failed decode changed point")
			}
			return
		}
		out, err := p.MarshalBinary()
		if err != nil || !bytes.Equal(out, raw) {
			t.Fatal("accepted noncanonical point")
		}
	})
}
