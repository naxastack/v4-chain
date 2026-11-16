package keeper

import (
	"bytes"
	"encoding/hex"
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	public "github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"testing"
)

func TestTSSAddressDerivationMatchesSharedImplementation(t *testing.T) {
	point, _ := hex.DecodeString("0279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798")
	root := registry.AddressRoot{Point: point, ChainCode: bytes.Repeat([]byte{7}, 32)}
	var shared public.PublicRoot
	copy(shared.Point[:], point)
	copy(shared.ChainCode[:], root.ChainCode)
	d := TSSPublicAddressDeriver{}
	for _, i := range []uint32{0, 1, 2, 9, (1 << 31) - 1} {
		path := []uint32{0, i}
		plan, e := public.DerivePath(shared, path)
		if e != nil {
			t.Fatal(e)
		}
		out, e := public.BuildOutput(plan)
		if e != nil {
			t.Fatal(e)
		}
		got, e := d.Derive(root, path)
		if e != nil || !bytes.Equal(got, out.Script) {
			t.Fatal(i, e)
		}
	}
	for _, path := range [][]uint32{nil, {0}, {1, 0}, {0, 1 << 31}} {
		if _, e := d.Derive(root, path); e == nil || errors.Is(e, registry.ErrInvalidIndexCandidate) {
			t.Fatal("invalid path treated as retryable", path, e)
		}
	}
	root.Point = nil
	if _, e := d.Derive(root, []uint32{0, 0}); e == nil || errors.Is(e, registry.ErrInvalidIndexCandidate) {
		t.Fatal("bad root treated as retryable", e)
	}
}
