package session_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/session"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
)

func TestPrivateDeliveryDoesNotReachThirdParty(t *testing.T) {
	m, k := testkit.Fixture(t, 3)
	r := session.NewRouter()
	defer r.Close()
	s, e := r.Subscribe(m, 2)
	if e != nil {
		t.Fatal(e)
	}
	f, e := wire.NewFrame(m, wire.Data, 1, 2, 1, 1, []byte("private"), k[1])
	if e != nil {
		t.Fatal(e)
	}
	fresh, e := s.Accept(context.Background(), f)
	if e != nil || !fresh {
		t.Fatal(e)
	}
	if fresh, e = s.Accept(context.Background(), f); e != nil || fresh {
		t.Fatal("duplicate delivered")
	}
	f.Payload = []byte("changed")
	f, e = wire.NewFrame(m, wire.Data, 1, 2, 1, 1, f.Payload, k[1])
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Accept(context.Background(), f); !errors.Is(e, tss.ErrConflict) {
		t.Fatalf("equivocation: %v", e)
	}
	r3 := session.NewRouter()
	defer r3.Close()
	s3, e := r3.Subscribe(m, 3)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s3.Accept(context.Background(), f); e == nil {
		t.Fatal("third party accepted private frame")
	}
	select {
	case <-s3.Messages():
		t.Fatal("third party received private bytes")
	default:
	}
}
func TestConcurrentIngressCannotOverReserve(t *testing.T) {
	m, keys := testkit.Fixture(t, 3)
	m.Limits.PeerFrames = 1
	r := session.NewRouter()
	defer r.Close()
	s, e := r.Subscribe(m, 2)
	if e != nil {
		t.Fatal(e)
	}
	f, _ := wire.NewFrame(m, wire.Data, 1, 2, 1, 1, []byte("public"), keys[1])
	sender, _ := m.Route(1)
	var wg sync.WaitGroup
	var accepted atomic.Int32
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := r.Reserve(sender.PeerID, f.Header, uint32(wire.MinFrameBytes+len(f.Payload))); e == nil {
				accepted.Add(1)
			}
		}()
	}
	wg.Wait()
	if accepted.Load() != 1 || s.Snapshot().Frames != 1 {
		t.Fatal("non-atomic reservation")
	}
}
func TestSubscriptionCloseUnblocksDelivery(t *testing.T) {
	m, k := testkit.Fixture(t, 3)
	m.Limits.Inbox = 1
	r := session.NewRouter()
	s, e := r.Subscribe(m, 2)
	if e != nil {
		t.Fatal(e)
	}
	f, _ := wire.NewFrame(m, wire.Data, 1, 2, 1, 1, []byte("one"), k[1])
	if _, e := s.Accept(context.Background(), f); e != nil {
		t.Fatal(e)
	}
	f, _ = wire.NewFrame(m, wire.Data, 1, 2, 1, 2, []byte("two"), k[1])
	done := make(chan error, 1)
	go func() { _, e := s.Accept(context.Background(), f); done <- e }()
	r.Unsubscribe(m.SessionID)
	select {
	case e := <-done:
		if e == nil {
			t.Fatal("closed delivery succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("delivery did not stop")
	}
	r.Close()
	r.Close()
}
func TestAtomicBudgetAndCanceledSubscription(t *testing.T) {
	m, k := testkit.Fixture(t, 3)
	m.Limits.PeerFrames = 1
	r := session.NewRouter()
	defer r.Close()
	s, e := r.Subscribe(m, 2)
	if e != nil {
		t.Fatal(e)
	}
	f, _ := wire.NewFrame(m, wire.Data, 1, 2, 1, 1, []byte("one"), k[1])
	member, _ := m.Route(1)
	p, e := r.Reserve(member.PeerID, f.Header, uint32(wire.MinFrameBytes+len(f.Payload)))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = r.Reserve(member.PeerID, f.Header, uint32(wire.MinFrameBytes+len(f.Payload))); !errors.Is(e, tss.ErrResource) {
		t.Fatalf("budget: %v", e)
	}
	r.Unsubscribe(m.SessionID)
	if p.Recheck() == nil {
		t.Fatal("stale reservation accepted")
	}
	if s.Snapshot().Frames != 1 {
		t.Fatal("budget double count")
	}
}
