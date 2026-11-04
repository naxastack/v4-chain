package session_test

import (
	"encoding/binary"
	"testing"

	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/session"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
)

func TestCertificateRequiresAllOriginalSignatures(t *testing.T) {
	m, keys := testkit.Fixture(t, 3)
	seq := uint32(1)
	next := func() uint32 { seq++; return seq }
	collector, e := session.NewBroadcast(m, 1, keys[1], &memoryEchoes{}, next)
	if e != nil {
		t.Fatal(e)
	}
	statement, _ := wire.NewFrame(m, wire.Data, 1, 0, 1, 1, []byte("public"), keys[1])
	if _, e := collector.OnStatement(statement); e != nil {
		t.Fatal(e)
	}
	var cert *wire.Frame
	for slot := uint16(1); slot <= 3; slot++ {
		b, _ := session.NewBroadcast(m, slot, keys[slot], &memoryEchoes{}, next)
		echo, e := b.OnStatement(statement)
		if e != nil {
			t.Fatal(e)
		}
		cert, e = collector.OnEcho(echo)
		if e != nil {
			t.Fatal(e)
		}
	}
	if cert == nil {
		t.Fatal("missing valid certificate")
	}
	for _, mutate := range []func([]byte) []byte{
		func(raw []byte) []byte {
			at := 4 + int(binary.BigEndian.Uint32(raw))
			binary.BigEndian.PutUint16(raw[at:], 2)
			return raw
		},
		func(raw []byte) []byte { raw[len(raw)-1] ^= 1; return raw },
		func(raw []byte) []byte {
			at := 4 + int(binary.BigEndian.Uint32(raw)) + 2
			n := int(binary.BigEndian.Uint32(raw[at:]))
			first := raw[at+4 : at+4+n]
			second := at + 4 + n
			copy(raw[second+4:second+4+n], first)
			return raw
		},
		func(raw []byte) []byte { return append(raw, 0) },
	} {
		payload := mutate(append([]byte(nil), cert.Payload...))
		forged, e := wire.NewFrame(m, wire.Certificate, 3, 0, 1, 999, payload, keys[3])
		if e != nil {
			t.Fatal(e)
		}
		receiver, _ := session.NewBroadcast(m, 2, keys[2], &memoryEchoes{}, next)
		if _, _, e := receiver.OnCertificate(forged); e == nil {
			t.Fatal("valid outer signature hid invalid inner certificate")
		}
	}
}

func TestEchoesCanArriveBeforeStatement(t *testing.T) {
	m, keys := testkit.Fixture(t, 3)
	seq := uint32(1)
	next := func() uint32 { seq++; return seq }
	receiver, _ := session.NewBroadcast(m, 3, keys[3], &memoryEchoes{}, next)
	f, _ := wire.NewFrame(m, wire.Data, 1, 0, 1, 1, []byte("public"), keys[1])
	for slot := uint16(1); slot < 3; slot++ {
		b, _ := session.NewBroadcast(m, slot, keys[slot], &memoryEchoes{}, next)
		echo, e := b.OnStatement(f)
		if e != nil {
			t.Fatal(e)
		}
		cert, e := receiver.OnEcho(echo)
		if e != nil || cert != nil {
			t.Fatal("early echoes certified without statement")
		}
	}
	echo, e := receiver.OnStatement(f)
	if e != nil {
		t.Fatal(e)
	}
	cert, e := receiver.OnEcho(echo)
	if e != nil || cert == nil {
		t.Fatalf("reordered echoes: %v", e)
	}
}
