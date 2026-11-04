package dkg_test

import (
	"bytes"
	"crypto/rand"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"github.com/libp2p/go-libp2p/core/crypto"
	"testing"
)

func fixture(t *testing.T) dkg.ActivationCertificate {
	t.Helper()
	m, keys := testkit.Fixture(t, 3)
	m.Operation = manifest.DKG
	auth := make([]dkg.AuthDescriptor, 3)
	var p adapter.PublicResult
	for i := range m.Next.Members {
		v := &m.Next.Members[i]
		_, pub, e := crypto.GenerateSecp256k1Key(rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		v.DKGAuthPublic, e = pub.Raw()
		if e != nil {
			t.Fatal(e)
		}
		var point [33]byte
		copy(point[:], v.DKGAuthPublic)
		auth[i], e = dkg.SignAuth(m.NetworkID, v.NodeID, v.PeerID, v.IdentityPublic, point, keys[v.Slot])
		if e != nil {
			t.Fatal(e)
		}
		p.VerificationShares = append(p.VerificationShares, adapter.PublicPoint{Slot: v.Slot, Point: point})
	}
	p.RootPoint = p.VerificationShares[0].Point
	_, _ = rand.Read(p.ChainCode[:])
	p.CommitmentDigest[0] = 1
	root, e := dkg.NewPublicRoot(m, auth, p)
	if e != nil {
		t.Fatal(e)
	}
	payload, e := dkg.PreparePayload(root)
	if e != nil {
		t.Fatal(e)
	}
	c := dkg.ActivationCertificate{Manifest: m, Auth: auth, Root: root}
	for slot := uint16(1); slot <= 3; slot++ {
		f, e := wire.NewFrame(m, wire.Data, slot, 0, dkg.PreparedPhase, 1, payload, keys[slot])
		if e != nil {
			t.Fatal(e)
		}
		c.Prepared = append(c.Prepared, f)
	}
	return c
}
func TestPublicRootAndActivationRoundtrip(t *testing.T) {
	c := fixture(t)
	raw, e := c.Root.Canonical()
	if e != nil {
		t.Fatal(e)
	}
	got, e := dkg.DecodePublicRoot(raw)
	if e != nil {
		t.Fatal(e)
	}
	a, _ := c.Root.Digest()
	b, _ := got.Digest()
	if a != b {
		t.Fatal("digest changed")
	}
	cert, e := c.Canonical()
	if e != nil {
		t.Fatal(e)
	}
	decoded, e := dkg.DecodeActivation(cert)
	if e != nil {
		t.Fatal(e)
	}
	back, e := decoded.Canonical()
	if e != nil || !bytes.Equal(back, cert) {
		t.Fatal("certificate changed")
	}
	for _, bad := range [][]byte{nil, raw[:len(raw)-1], append(bytes.Clone(raw), 0), bytes.Repeat([]byte{255}, 8193)} {
		if _, e := dkg.DecodePublicRoot(bad); e == nil {
			t.Fatal("malformed root accepted")
		}
	}
	for _, bad := range [][]byte{nil, cert[:len(cert)-1], append(bytes.Clone(cert), 0), bytes.Repeat([]byte{255}, 32769)} {
		if _, e := dkg.DecodeActivation(bad); e == nil {
			t.Fatal("malformed certificate accepted")
		}
	}
}
func TestActivationRejectsMissingRepeatedAndMixedSignatures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*dkg.ActivationCertificate)
	}{
		{"threshold-only", func(c *dkg.ActivationCertificate) { c.Prepared = c.Prepared[:2] }},
		{"duplicate", func(c *dkg.ActivationCertificate) { c.Prepared[2] = c.Prepared[1] }},
		{"signature", func(c *dkg.ActivationCertificate) { c.Prepared[0].Signature[0] ^= 1 }},
		{"session", func(c *dkg.ActivationCertificate) { c.Manifest.SessionID[0] ^= 1 }},
		{"network", func(c *dkg.ActivationCertificate) { c.Manifest.NetworkID[0] ^= 1 }},
		{"root", func(c *dkg.ActivationCertificate) { c.Root.RootPoint = c.Root.VerificationShares[1].Point }},
		{"chain-code", func(c *dkg.ActivationCertificate) { c.Root.ChainCode[0] ^= 1 }},
		{"auth-binding", func(c *dkg.ActivationCertificate) { c.Auth[0].NodeID = "other" }},
		{"auth-signature", func(c *dkg.ActivationCertificate) { c.Auth[0].Signature[0] ^= 1 }},
		{"payload", func(c *dkg.ActivationCertificate) {
			c.Prepared[0].Payload = bytes.Clone(c.Prepared[0].Payload)
			c.Prepared[0].Payload[2] ^= 1
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := fixture(t)
			tc.mutate(&c)
			if c.Validate() == nil {
				t.Fatal("invalid activation accepted")
			}
		})
	}
}
func FuzzPublicContracts(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 1, 255, 255})
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 32769 {
			return
		}
		_, _ = dkg.DecodePublicRoot(raw)
		_, _ = dkg.DecodeActivation(raw)
	})
}
