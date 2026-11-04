package taurus_test

import (
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"testing"
)

func FuzzBoundedSDKEnvelope(f *testing.F) {
	m := fixture(f)
	h, c, e := adapter.NewSession(m, 1)
	if e != nil {
		f.Fatal(e)
	}
	msg := <-h.Listen()
	raw, e := c.Encode(msg)
	h.Stop()
	if e != nil {
		f.Fatal(e)
	}
	other, decoder, e := adapter.NewSession(m, 2)
	if e != nil {
		f.Fatal(e)
	}
	other.Stop()
	f.Add(raw)
	f.Add([]byte{})
	f.Add([]byte{255, 255, 255, 255})
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 8193 {
			return
		}
		_, _ = decoder.Decode(raw, 1, 0)
	})
}
