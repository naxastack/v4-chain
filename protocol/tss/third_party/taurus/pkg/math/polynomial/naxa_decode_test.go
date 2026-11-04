package polynomial

import (
	"encoding/binary"
	"github.com/fxamacker/cbor/v2"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"runtime"
	"testing"
)

func TestNaxaExponentShortInput(t *testing.T) {
	for n := 0; n < 4; n++ {
		func() {
			defer func() {
				if recover() != nil {
					t.Errorf("short input length %d panicked", n)
				}
			}()
			e := EmptyExponent(curve.Secp256k1{})
			if e.UnmarshalBinary(make([]byte, n)) == nil {
				t.Error("short input accepted")
			}
		}()
	}
}
func TestNaxaExponentLargeCountBeforeAllocation(t *testing.T) {
	raw := make([]byte, 5)
	binary.BigEndian.PutUint32(raw, 65536)
	raw[4] = 0xa0
	runtime.GC()
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	err := EmptyExponent(curve.Secp256k1{}).UnmarshalBinary(raw)
	runtime.ReadMemStats(&b)
	if err == nil {
		t.Fatal("invalid count accepted")
	}
	if b.TotalAlloc-a.TotalAlloc > 1<<20 {
		t.Fatalf("allocation followed untrusted count: %d", b.TotalAlloc-a.TotalAlloc)
	}
}
func TestNaxaExponentRequiresExactFields(t *testing.T) {
	p, _ := curve.Secp256k1{}.NewBasePoint().MarshalBinary()
	body, _ := cbor.Marshal(map[string]interface{}{"Coefficients": [][]byte{p}})
	raw := make([]byte, 4)
	binary.BigEndian.PutUint32(raw, 1)
	raw = append(raw, body...)
	if EmptyExponent(curve.Secp256k1{}).UnmarshalBinary(raw) == nil {
		t.Fatal("missing IsConstant accepted")
	}
}
