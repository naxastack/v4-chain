package manifest_test

import (
	"encoding/json"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"testing"
)

func FuzzManifestDecode(f *testing.F) {
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"Version":1,"Version":2}`))
	seed, e := json.Marshal(fixture(f, 3))
	if e != nil {
		f.Fatal(e)
	}
	f.Add(seed)
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > manifest.MaxManifestBytes+1 {
			return
		}
		m, e := manifest.Decode(raw)
		if e == nil {
			canonical, e := m.CanonicalBytes()
			if e != nil || len(canonical) > manifest.MaxManifestBytes {
				t.Fatal("accepted invalid manifest")
			}
			encoded, e := json.Marshal(m)
			if e != nil {
				t.Fatal(e)
			}
			decoded, e := manifest.Decode(encoded)
			if e != nil {
				t.Fatal(e)
			}
			a, _ := m.Digest()
			b, _ := decoded.Digest()
			if a != b {
				t.Fatal("manifest digest changed on JSON roundtrip")
			}
		}
	})
}
