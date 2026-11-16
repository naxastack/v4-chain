package registry

import (
	"encoding/hex"
	"testing"
)

// Constants were independently calculated from the documented big-endian framed
// fields with Python hashlib/struct, not by calling the implementation under test.
func TestCanonicalAddressRegistryV2Vectors(t *testing.T) {
	s, p, at := derivedFixture(t)
	m, e := CaptureManifestV2(s)
	if e != nil {
		t.Fatal(e)
	}
	if hex.EncodeToString(m.EventDigest) != "ee0fed689f649f100da096ce2af19552c2a36f09e84d5347aeca891bc2b3d98a" || hex.EncodeToString(m.ControlDigest) != "4e101c180593bdf9c48bf54e9cf3a0c8f1c648c1bd3c84f7b1c6f480979e4a7c" {
		t.Fatal("initial digest changed", m)
	}
	if _, e = RequestDerived(s, p.ChainID, []byte("alice"), at, p.Root, testPublicDeriver{}); e != nil {
		t.Fatal(e)
	}
	m, e = CaptureManifestV2(s)
	if e != nil {
		t.Fatal(e)
	}
	if hex.EncodeToString(m.EventDigest) != "258d1eb238ab215e01910071103159a451ae1488ff4d3dca0b7cdcd7f2b17d40" || hex.EncodeToString(m.ControlDigest) != "149d036edb0e4d2dccb119f36d5af727f2970f0492b29a54830dafcde4008f02" {
		t.Fatal("revision digest changed", m)
	}
}
