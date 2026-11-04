package taurus_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/libp2p/go-libp2p/core/crypto"
	"testing"
)

func fixture(t testing.TB) manifest.Manifest {
	t.Helper()
	m, _ := testkit.Fixture(t, 3)
	m.Operation = manifest.DKG
	m.Limits.ProbeMS = 60000
	for i := range m.Next.Members {
		_, pub, e := crypto.GenerateSecp256k1Key(rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		m.Next.Members[i].DKGAuthPublic, e = pub.Raw()
		if e != nil {
			t.Fatal(e)
		}
	}
	return m
}
func TestDKGOperationAdmission(t *testing.T) {
	m := fixture(t)
	if e := m.ValidateRuntime(); e != nil {
		t.Fatal(e)
	}
	m.NextEpoch = 2
	if m.ValidateRuntime() == nil {
		t.Fatal("initial DKG epoch accepted")
	}
	m = fixture(t)
	m.Next.Members[0].DKGAuthPublic = nil
	if m.ValidateRuntime() == nil {
		t.Fatal("missing authentication point accepted")
	}
	m, _ = testkit.Fixture(t, 3)
	m.Limits.ProbeMS = 60000
	if m.ValidateRuntime() == nil {
		t.Fatal("probe timeout relaxed")
	}
}
func TestSDKEnvelopeStrictContext(t *testing.T) {
	m := fixture(t)
	a, ca, e := adapter.NewSession(m, 1)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Stop()
	b, cb, e := adapter.NewSession(m, 2)
	if e != nil {
		t.Fatal(e)
	}
	defer b.Stop()
	msg := <-a.Listen()
	raw, e := ca.Encode(msg)
	if e != nil {
		t.Fatal(e)
	}
	got, e := cb.Decode(raw, 1, 0)
	if e != nil || !bytes.Equal(got.Data, msg.Data) {
		t.Fatalf("valid message %v", e)
	}
	if !bytes.Equal(msg.Hash(), got.Hash()) {
		t.Fatal("SDK message hash changed after envelope roundtrip")
	}
	copyMsg := *msg
	copyMsg.BroadcastVerification = []byte{}
	if _, e := ca.Encode(&copyMsg); e == nil {
		t.Fatal("noncanonical empty verification slice admitted")
	}
	for _, bad := range [][]byte{nil, raw[:len(raw)-1], append(bytes.Clone(raw), 0), bytes.Repeat([]byte{0xff}, 8193)} {
		if _, e := cb.Decode(bad, 1, 0); e == nil {
			t.Fatal("invalid envelope accepted")
		}
	}
	if _, e := cb.Decode(raw, 3, 0); !errors.Is(e, tss.ErrAuth) {
		t.Fatal("wrong origin accepted")
	}
	if _, e := cb.Decode(raw, 1, 2); e == nil {
		t.Fatal("broadcast/private header mismatch accepted")
	}
	mut := bytes.Clone(raw)
	mut[4] ^= 1
	if _, e := cb.Decode(mut, 1, 0); e == nil {
		t.Fatal("wrong SSID accepted")
	}
}
