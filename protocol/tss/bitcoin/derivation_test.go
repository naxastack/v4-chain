package bitcoin

import (
	"bytes"
	"encoding/hex"
	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
	"testing"
)

func testRoot(t *testing.T) PublicRoot {
	t.Helper()
	raw, _ := hex.DecodeString("0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798")
	root := PublicRoot{ChainCode: [32]byte{7}}
	copy(root.Point[:], raw)
	return root
}
func TestSharedPublicDerivationBoundaries(t *testing.T) {
	root := testRoot(t)
	for _, path := range [][]uint32{nil, {1 << 31}, make([]uint32, 9)} {
		if _, e := DerivePath(root, path); e == nil {
			t.Fatal("invalid path accepted")
		}
	}
	zero := func(raw []byte) []byte { clear(raw[:32]); return raw }
	p, e := derivePath(root, []uint32{0}, zero)
	if e != nil || p.Leaf.Point != root.Point {
		t.Fatal("valid zero offset rejected", e)
	}
	if _, e = derivePath(root, []uint32{0}, func(raw []byte) []byte { copy(raw[:32], bytes.Repeat([]byte{255}, 32)); return raw }); e == nil {
		t.Fatal("out of range offset accepted")
	}
	if _, e = derivePath(root, []uint32{0}, func(raw []byte) []byte { return raw[:63] }); e == nil {
		t.Fatal("short HMAC accepted")
	}
	plan, e := DerivePath(root, []uint32{0, 1})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = buildOutput(plan, func([]byte) []byte { return make([]byte, 32) }); e != nil {
		t.Fatal("zero tweak rejected", e)
	}
	if _, e = buildOutput(plan, func([]byte) []byte { return bytes.Repeat([]byte{255}, 32) }); e == nil {
		t.Fatal("out of range tweak accepted")
	}
}
func TestSharedBIP32PublishedVector(t *testing.T) {
	seed, _ := hex.DecodeString("000102030405060708090a0b0c0d0e0f")
	master, e := hdkeychain.NewMaster(seed, &chaincfg.RegressionNetParams)
	if e != nil {
		t.Fatal(e)
	}
	parent, e := master.Derive(hdkeychain.HardenedKeyStart)
	if e != nil {
		t.Fatal(e)
	}
	pub, e := parent.Neuter()
	if e != nil {
		t.Fatal(e)
	}
	pk, e := pub.ECPubKey()
	if e != nil {
		t.Fatal(e)
	}
	root := PublicRoot{}
	copy(root.Point[:], pk.SerializeCompressed())
	copy(root.ChainCode[:], pub.ChainCode())
	plan, e := DerivePath(root, []uint32{1})
	if e != nil {
		t.Fatal(e)
	}
	expected, e := hdkeychain.NewKeyFromString("xpub6ASuArnXKPbfEwhqN6e3mwBcDTgzisQN1wXN9BJcM47sSikHjJf3UFHKkNAWbWMiGj7Wf5uMash7SyYq527Hqck2AxYysAA7xmALppuCkwQ")
	if e != nil {
		t.Fatal(e)
	}
	key, e := expected.ECPubKey()
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(plan.Leaf.Point[:], key.SerializeCompressed()) || !bytes.Equal(plan.Leaf.ChainCode[:], expected.ChainCode()) {
		t.Fatal("published BIP32 vector mismatch")
	}
}
func TestLocalSignerRejectsTypedNil(t *testing.T) {
	root := testRoot(t)
	plan, e := DerivePath(root, []uint32{0})
	if e != nil {
		t.Fatal(e)
	}
	out, e := BuildOutput(plan)
	if e != nil {
		t.Fatal(e)
	}
	p, _ := strictPoint(root.Point[:])
	scalar := group.NewScalar()
	raw := make([]byte, 32)
	raw[31] = 1
	scalar.UnmarshalBinary(raw)
	points := party.NewPointMap(map[party.ID]curve.Point{"A": p, "B": pointCopy(p)})
	var nilScalar *curve.Secp256k1Scalar
	cfg := &frost.Config{ID: "A", Threshold: 1, PrivateShare: nilScalar, PublicKey: p, ChainKey: root.ChainCode[:], VerificationShares: points}
	if _, e = PrepareLocalSigner(cfg, plan, out); e == nil {
		t.Fatal("typed nil share accepted")
	}
	var nilPoint *curve.Secp256k1Point
	cfg.PrivateShare = scalar
	cfg.PublicKey = nilPoint
	if _, e = PrepareLocalSigner(cfg, plan, out); e == nil {
		t.Fatal("typed nil public key accepted")
	}
}
