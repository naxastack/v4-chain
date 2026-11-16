package scriptpolicy

import (
	"bytes"
	"testing"
)

func TestControlledScriptEncodings(t *testing.T) {
	for _, s := range [][]byte{append([]byte{0, 20}, bytes.Repeat([]byte{1}, 20)...), append([]byte{0x51, 32}, bytes.Repeat([]byte{2}, 32)...)} {
		if err := ValidateControlledScript(s); err != nil {
			t.Fatal(err)
		}
		a, err := EncodeAddress(s, "regtest")
		if err != nil || len(a) == 0 {
			t.Fatal(a, err)
		}
		if _, err = EncodeAddress(s, "mainnet"); err == nil {
			t.Fatal("unapproved network accepted")
		}
	}
	for _, s := range [][]byte{nil, {0x51, 32}, append([]byte{0, 32}, make([]byte, 32)...), append([]byte{0x52, 32}, make([]byte, 32)...), append([]byte{0x51, 31}, make([]byte, 31)...)} {
		if ValidateControlledScript(s) == nil {
			t.Fatalf("invalid script accepted: %x", s)
		}
	}
}
