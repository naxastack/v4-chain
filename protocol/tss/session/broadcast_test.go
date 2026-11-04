package session_test

import (
	"errors"
	"testing"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/session"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
)

type memoryEchoes struct {
	values map[[32]byte][32]byte
	fail   bool
}

func (j *memoryEchoes) RecordEcho(_ [32]byte, k, d [32]byte) error {
	if j.fail {
		return tss.ErrIO
	}
	if j.values == nil {
		j.values = map[[32]byte][32]byte{}
	}
	if old, ok := j.values[k]; ok && old != d {
		return tss.ErrConflict
	}
	j.values[k] = d
	return nil
}

func TestBroadcastEquivocationCannotCertify(t *testing.T) {
	m, keys := testkit.Fixture(t, 3)
	nodes := make([]*session.Broadcast, 3)
	journals := make([]*memoryEchoes, 3)
	for i := range nodes {
		j := &memoryEchoes{}
		journals[i] = j
		seq := uint32(100)
		next := func() uint32 { seq++; return seq }
		b, e := session.NewBroadcast(m, uint16(i+1), keys[uint16(i+1)], j, next)
		if e != nil {
			t.Fatal(e)
		}
		nodes[i] = b
	}
	statement, e := wire.NewFrame(m, wire.Data, 1, 0, 1, 1, []byte("public"), keys[1])
	if e != nil {
		t.Fatal(e)
	}
	echoes := make([]wire.Frame, 3)
	for i, b := range nodes {
		echoes[i], e = b.OnStatement(statement)
		if e != nil {
			t.Fatal(e)
		}
	}
	var cert *wire.Frame
	for _, echo := range echoes {
		cert, e = nodes[0].OnEcho(echo)
		if e != nil {
			t.Fatal(e)
		}
	}
	if cert == nil {
		t.Fatal("complete echo set did not certify")
	}
	for _, b := range nodes {
		got, fresh, e := b.OnCertificate(*cert)
		if e != nil || !fresh || string(got.Payload) != "public" {
			t.Fatalf("certificate: %v", e)
		}
		if _, fresh, e := b.OnCertificate(*cert); e != nil || fresh {
			t.Fatal("certificate delivered twice")
		}
	}
	bad, e := wire.NewFrame(m, wire.Data, 1, 0, 1, 1, []byte("different"), keys[1])
	if e != nil {
		t.Fatal(e)
	}
	if _, e := nodes[0].OnStatement(bad); !errors.Is(e, tss.ErrConflict) {
		t.Fatalf("conflicting statement: %v", e)
	}
	// A fresh local receiver must reject a certificate missing an echo.
	cert.Payload = cert.Payload[:len(cert.Payload)-1]
	if _, _, e := nodes[1].OnCertificate(*cert); e == nil {
		t.Fatal("truncated proof accepted")
	}
}

func TestEchoWriteFailureDoesNotSign(t *testing.T) {
	m, keys := testkit.Fixture(t, 3)
	calls := 0
	next := func() uint32 { calls++; return uint32(calls) }
	b, e := session.NewBroadcast(m, 2, keys[2], &memoryEchoes{fail: true}, next)
	if e != nil {
		t.Fatal(e)
	}
	f, _ := wire.NewFrame(m, wire.Data, 1, 0, 1, 1, []byte("public"), keys[1])
	if _, e := b.OnStatement(f); !errors.Is(e, tss.ErrIO) {
		t.Fatalf("write failure: %v", e)
	}
	if calls != 0 {
		t.Fatal("echo signing started before durable record")
	}
}
