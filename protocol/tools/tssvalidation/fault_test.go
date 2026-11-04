package tssvalidation

import (
	"context"
	"crypto/sha256"
	"errors"
	"testing"

	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
)

func TestSessionFaults(t *testing.T) {
	f, e := RunFixture([]party.ID{"A", "B", "C"}, 2)
	if e != nil {
		t.Fatal(e)
	}
	p, e := DerivePath(f.Root(), []uint32{0, 1})
	if e != nil {
		t.Fatal(e)
	}
	out, e := BuildOutput(p)
	if e != nil {
		t.Fatal(e)
	}
	set, e := PrepareSigners(f, p, out)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		name string
		opt  driveOptions
	}{
		{"limit", driveOptions{maxDeliveries: 1}},
		{"duplicate-replay", driveOptions{replay: true}},
		{"drop", driveOptions{mutate: func(*protocol.Message) *protocol.Message { return nil }}},
		{"wrong-ssid", driveOptions{mutate: func(m *protocol.Message) *protocol.Message { m.SSID = []byte("wrong"); return m }}},
		{"malformed-cbor", driveOptions{mutate: func(m *protocol.Message) *protocol.Message { m.Data = []byte{0xff}; return m }}},
		{"empty-commitment", driveOptions{mutate: func(m *protocol.Message) *protocol.Message { m.Data = []byte{0xa0}; return m }}},
		{"oversize", driveOptions{mutate: func(m *protocol.Message) *protocol.Message { m.Data = make([]byte, 16*1024+1); return m }}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ids := []party.ID{"A", "B"}
			starts := map[party.ID]protocol.StartFunc{}
			msg := sha256.Sum256([]byte("public"))
			for _, id := range ids {
				starts[id] = frost.SignTaproot(set.configs[id], ids, msg[:])
			}
			binding, e := sessionBinding("fault-test", nil)
			if e != nil {
				t.Fatal(e)
			}
			if _, e := drive(context.Background(), ids, starts, binding, tc.opt); e == nil {
				t.Fatal("fault accepted")
			}
		})
	}
}

func TestReshareRollback(t *testing.T) {
	f, e := RunFixture([]party.ID{"A", "B", "C"}, 2)
	if e != nil {
		t.Fatal(e)
	}
	before := privateSnapshot(f)
	_, e = reshare(context.Background(), f, []party.ID{"D", "E", "F"}, func() error { return errors.New("test failure after refresh") })
	if e == nil || privateSnapshot(f) != before {
		t.Fatal("partial migration activated")
	}
}

func TestSessionBudgetAndMixedEpoch(t *testing.T) {
	f, e := RunFixture([]party.ID{"A", "B", "C"}, 2)
	if e != nil {
		t.Fatal(e)
	}
	p, e := DerivePath(f.Root(), []uint32{0, 1})
	if e != nil {
		t.Fatal(e)
	}
	out, e := BuildOutput(p)
	if e != nil {
		t.Fatal(e)
	}
	s, e := PrepareSigners(f, p, out)
	if e != nil {
		t.Fatal(e)
	}
	next, e := RefreshFixture(context.Background(), f)
	if e != nil {
		t.Fatal(e)
	}
	other, e := PrepareSigners(next, p, out)
	if e != nil {
		t.Fatal(e)
	}
	s.configs["B"] = other.configs["B"]
	if _, e := RunThresholdSign(context.Background(), s, []party.ID{"A", "B"}, [32]byte{}); e == nil {
		t.Fatal("mixed epochs accepted")
	}
	activeSessions <- struct{}{}
	activeSessions <- struct{}{}
	_, e = drive(context.Background(), []party.ID{"A", "B"}, nil, nil, driveOptions{})
	<-activeSessions
	<-activeSessions
	if e == nil {
		t.Fatal("third session accepted")
	}
}

func TestReorderedAndMidSessionCancel(t *testing.T) {
	f, e := RunFixture([]party.ID{"A", "B", "C"}, 2)
	if e != nil {
		t.Fatal(e)
	}
	p, e := DerivePath(f.Root(), []uint32{0, 1})
	if e != nil {
		t.Fatal(e)
	}
	out, e := BuildOutput(p)
	if e != nil {
		t.Fatal(e)
	}
	s, e := PrepareSigners(f, p, out)
	if e != nil {
		t.Fatal(e)
	}
	ids := []party.ID{"A", "B", "C"}
	makeStarts := func() map[party.ID]protocol.StartFunc {
		starts := map[party.ID]protocol.StartFunc{}
		for _, id := range ids {
			starts[id] = frost.SignTaproot(s.configs[id], ids, make([]byte, 32))
		}
		return starts
	}
	binding, e := sessionBinding("order-test", nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := drive(context.Background(), ids, makeStarts(), binding, driveOptions{reverse: true}); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	binding, e = sessionBinding("order-test-cancel", nil)
	if e != nil {
		t.Fatal(e)
	}
	if _, e := drive(ctx, ids, makeStarts(), binding, driveOptions{mutate: func(m *protocol.Message) *protocol.Message { cancel(); return m }}); e == nil {
		t.Fatal("mid-session cancel ignored")
	}
	// Cancellation is terminal; a new invocation uses a fresh internally bound ID.
	if _, e := RunThresholdSign(context.Background(), s, ids[:2], [32]byte{}); e != nil {
		t.Fatal(e)
	}
}

func TestConcurrentIndependentSessions(t *testing.T) {
	f, e := RunFixture([]party.ID{"A", "B", "C"}, 2)
	if e != nil {
		t.Fatal(e)
	}
	p, e := DerivePath(f.Root(), []uint32{0, 1})
	if e != nil {
		t.Fatal(e)
	}
	out, e := BuildOutput(p)
	if e != nil {
		t.Fatal(e)
	}
	s, e := PrepareSigners(f, p, out)
	if e != nil {
		t.Fatal(e)
	}
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { _, e := RunThresholdSign(context.Background(), s, []party.ID{"A", "B"}, [32]byte{}); errs <- e }()
	}
	for i := 0; i < 2; i++ {
		if e := <-errs; e != nil {
			t.Fatal(e)
		}
	}
}
