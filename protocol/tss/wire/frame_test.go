package wire_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/session"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
)

type counted struct {
	io.Reader
	n int
}

func (c *counted) Read(p []byte) (int, error) { n, e := c.Reader.Read(p); c.n += n; return n, e }
func TestRejectFrameBeforePayloadAllocation(t *testing.T) {
	m, keys := testkit.Fixture(t, 3)
	r := session.NewRouter()
	defer r.Close()
	if _, err := r.Subscribe(m, 2); err != nil {
		t.Fatal(err)
	}
	f, err := wire.NewFrame(m, wire.Data, 1, 2, 1, 1, []byte("private"), keys[1])
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	bad := append([]byte(nil), raw...)
	binary.BigEndian.PutUint32(bad[:4], 65537)
	c := &counted{Reader: bytes.NewReader(bad)}
	if _, err := wire.ReadFrame(context.Background(), c, m.Next.Members[0].PeerID, r); err == nil || c.n != 4 {
		t.Fatalf("large frame consumed %d: %v", c.n, err)
	}
	bad = append([]byte(nil), raw...)
	bad[4+40]++
	c = &counted{Reader: bytes.NewReader(bad)}
	if _, err := wire.ReadFrame(context.Background(), c, m.Next.Members[0].PeerID, r); err == nil || c.n != 122 {
		t.Fatalf("unknown session consumed %d: %v", c.n, err)
	}
	for _, index := range []int{4, 8, 10, 11, 118, len(raw) - 1} {
		bad = append([]byte(nil), raw...)
		bad[index] ^= 0x80
		if _, err := wire.ReadFrame(context.Background(), bytes.NewReader(bad), m.Next.Members[0].PeerID, r); err == nil {
			t.Fatalf("tampered frame accepted at %d", index)
		}
	}
	got, err := wire.ReadFrame(context.Background(), bytes.NewReader(raw), m.Next.Members[0].PeerID, r)
	if err != nil || !bytes.Equal(got.Payload, f.Payload) {
		t.Fatalf("valid frame: %v", err)
	}
}

func FuzzFrameHeader(f *testing.F) {
	f.Add([]byte{0, 0, 0, 0})
	f.Add(bytes.Repeat([]byte{255}, 200))
	m, keys := testkit.Fixture(f, 3)
	seed, e := wire.NewFrame(m, wire.Data, 1, 2, 1, 1, []byte("public-fuzz-seed"), keys[1])
	if e != nil {
		f.Fatal(e)
	}
	raw, e := seed.Bytes()
	if e != nil {
		f.Fatal(e)
	}
	f.Add(raw)
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 70000 {
			return
		}
		r := session.NewRouter()
		defer r.Close()
		if _, e := r.Subscribe(m, 2); e != nil {
			t.Fatal(e)
		}
		_, _ = wire.ReadFrame(context.Background(), bytes.NewReader(b), m.Next.Members[0].PeerID, r)
	})
}
