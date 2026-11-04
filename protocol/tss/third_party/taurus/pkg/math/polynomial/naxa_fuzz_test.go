package polynomial

import (
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"testing"
)

func FuzzNaxaExponentBoundedDecode(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 0, 0})
	f.Add([]byte{255, 255, 255, 255, 0})
	f.Add([]byte{0, 0, 0, 101, 0})
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 8193 {
			return
		}
		p := EmptyExponent(curve.Secp256k1{})
		_ = p.UnmarshalBinary(raw)
	})
}
