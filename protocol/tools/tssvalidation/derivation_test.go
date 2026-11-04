package tssvalidation

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
)

func TestBIP32PublicConformance(t *testing.T) {
	// BIP32 test vector 1 seed. Hardened prefixes are prepared by the reference
	// library; our adapter only derives the nonhardened suffix [1].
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
	p, e := DerivePath(root, []uint32{1})
	if e != nil {
		t.Fatal(e)
	}
	ref, e := pub.Derive(1)
	if e != nil {
		t.Fatal(e)
	}
	refpk, e := ref.ECPubKey()
	if e != nil {
		t.Fatal(e)
	}
	// Published BIP32 vector 1 m/0H/1 expected xpub (btcutil v1.1.5 vector table).
	expected, e := hdkeychain.NewKeyFromString("xpub6ASuArnXKPbfEwhqN6e3mwBcDTgzisQN1wXN9BJcM47sSikHjJf3UFHKkNAWbWMiGj7Wf5uMash7SyYq527Hqck2AxYysAA7xmALppuCkwQ")
	if e != nil {
		t.Fatal(e)
	}
	expectedPK, e := expected.ECPubKey()
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(p.Leaf.Point[:], expectedPK.SerializeCompressed()) || !bytes.Equal(p.Leaf.ChainCode[:], expected.ChainCode()) {
		t.Fatal("published BIP32 vector mismatch")
	}
	if !bytes.Equal(p.Leaf.Point[:], refpk.SerializeCompressed()) || !bytes.Equal(p.Leaf.ChainCode[:], ref.ChainCode()) {
		t.Fatal("BIP32 mismatch")
	}
}

func TestPublicBoundaries(t *testing.T) {
	f, e := RunFixture([]party.ID{"A", "B", "C"}, 2)
	if e != nil {
		t.Fatal(e)
	}
	for _, path := range [][]uint32{nil, {1 << 31}, make([]uint32, 9)} {
		if _, e := DerivePath(f.Root(), path); e == nil {
			t.Fatal("bad path accepted")
		}
	}
	zero := func(b []byte) []byte { copy(b[:32], make([]byte, 32)); return b }
	p, e := derivePath(f.Root(), []uint32{1}, zero)
	if e != nil {
		t.Fatal(e)
	}
	if p.Leaf.Point != f.Root().Point {
		t.Fatal("zero offset rejected")
	}
	bad := func(b []byte) []byte {
		for i := 0; i < 32; i++ {
			b[i] = 0xff
		}
		return b
	}
	if _, e := derivePath(f.Root(), []uint32{1}, bad); e == nil {
		t.Fatal("out-of-range offset accepted")
	}
	neg, e := strictScalar(make([]byte, 32))
	if e != nil {
		t.Fatal(e)
	}
	_ = neg
	// K + (-k)G = identity, using a deliberately public synthetic test scalar.
	var scalar [32]byte
	scalar[31] = 7
	k, e := strictScalar(scalar[:])
	if e != nil {
		t.Fatal(e)
	}
	r := f.Root()
	enc, _ := k.ActOnBase().MarshalBinary()
	copy(r.Point[:], enc)
	infinity := func(b []byte) []byte { nb, _ := scalarCopy(k).Negate().MarshalBinary(); copy(b[:32], nb); return b }
	if _, e := derivePath(r, []uint32{1}, infinity); e == nil {
		t.Fatal("identity child accepted")
	}
	p, e = DerivePath(f.Root(), []uint32{0, 1})
	if e != nil {
		t.Fatal(e)
	}
	if _, e := buildOutput(p, func([]byte) []byte { return bytes.Repeat([]byte{0xff}, 32) }); e == nil {
		t.Fatal("bad tweak accepted")
	}
	if _, e := buildOutput(p, func([]byte) []byte { return make([]byte, 32) }); e != nil {
		t.Fatal("zero tweak rejected")
	}
	out, e := BuildOutput(p)
	if e != nil {
		t.Fatal(e)
	}
	out.Key[0] ^= 1
	if _, e := PrepareSigners(f, p, out); e == nil {
		t.Fatal("wrong output accepted")
	}
	p.Steps[0].ChainCode[0] ^= 1
	out, e = BuildOutput(p)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := PrepareSigners(f, p, out); e == nil {
		t.Fatal("inconsistent step accepted")
	}
}

func TestLeafParityCombinations(t *testing.T) {
	var scalar [32]byte
	scalar[31] = 7
	k, e := strictScalar(scalar[:])
	if e != nil {
		t.Fatal(e)
	}
	root := PublicRoot{}
	enc, _ := k.ActOnBase().MarshalBinary()
	copy(root.Point[:], enc)
	seen := map[[2]bool]bool{}
	for i := uint32(0); i < 128; i++ {
		p, e := DerivePath(root, []uint32{i})
		if e != nil {
			t.Fatal(e)
		}
		o, e := BuildOutput(p)
		if e != nil {
			t.Fatal(e)
		}
		seen[[2]bool{o.InternalOdd, o.OutputOdd}] = true
	}
	if len(seen) != 4 {
		t.Fatal("parity coverage incomplete")
	}
	p := DerivationPlan{Leaf: root}
	internal := scalarCopy(k)
	if !k.ActOnBase().(*curve.Secp256k1Point).HasEvenY() {
		internal.Negate()
	}
	bad, _ := internal.Negate().MarshalBinary()
	if _, e := buildOutput(p, func([]byte) []byte { return bad }); e == nil {
		t.Fatal("identity output accepted")
	}
}
