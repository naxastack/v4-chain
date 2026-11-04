package libp2p

import (
	"context"
	"testing"
	"time"

	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/session"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"go.uber.org/goleak"
)

func TestT06PartitionTransport(t *testing.T) {
	requireNetwork(t)
	leakOptions := goleak.IgnoreCurrent()
	t.Cleanup(func() { goleak.VerifyNone(t, leakOptions) })
	m, _, ids := testkit.LocalNodes(t, 3)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var hosts []*Host
	var subs []*session.Subscription
	for i := 0; i < 3; i++ {
		r := session.NewRouter()
		s, e := r.Subscribe(m, uint16(i+1))
		if e != nil {
			t.Fatal(e)
		}
		h, e := NewHost(ctx, ids[i], m, uint16(i+1), r, s)
		if e != nil {
			t.Fatal(e)
		}
		hosts = append(hosts, h)
		subs = append(subs, s)
		t.Cleanup(func() {
			c, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			if e := h.Close(c); e != nil {
				t.Error(e)
			}
			r.Close()
		})
	}
	for _, h := range hosts {
		if e := h.DialPeers(ctx); e != nil {
			t.Fatal(e)
		}
	}
	frame, e := wire.NewFrame(m, wire.Data, 1, 2, 1, 1, []byte("before-partition"), ids[0])
	if e != nil {
		t.Fatal(e)
	}
	if e = hosts[0].Send(ctx, 2, frame); e != nil {
		t.Fatal(e)
	}
	select {
	case <-subs[1].Messages():
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	// Internal atomic gate has no exported setter or production CLI control.
	for _, h := range hosts {
		h.gate.blocked.Store(true)
	}
	for _, h := range hosts {
		for _, id := range h.h.Network().Peers() {
			if e = h.h.Network().ClosePeer(id); e != nil {
				t.Fatal(e)
			}
		}
	}
	for i, h := range hosts[:2] {
		target := uint16(2 - i)
		f, e := wire.NewFrame(m, wire.Data, uint16(i+1), target, 1, 2, []byte("partitioned"), ids[i])
		if e != nil {
			t.Fatal(e)
		}
		bounded, stop := context.WithTimeout(ctx, 300*time.Millisecond)
		e = h.Send(bounded, target, f)
		stop()
		if e == nil {
			t.Fatal("partition allowed redial/send")
		}
	}
	for _, s := range subs {
		select {
		case <-s.Messages():
			t.Fatal("partition delivered payload")
		default:
		}
	}
	for _, h := range hosts {
		h.gate.blocked.Store(false)
	}
	recovered, e := wire.NewFrame(m, wire.Data, 1, 2, 1, 3, []byte("after-partition"), ids[0])
	if e != nil {
		t.Fatal(e)
	}
	if e = hosts[0].Send(ctx, 2, recovered); e != nil {
		t.Fatal(e)
	}
	select {
	case f := <-subs[1].Messages():
		if string(f.Payload) != "after-partition" {
			t.Fatal("wrong recovered frame")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	// The authenticated original frame cannot cause a second logical delivery.
	if e = hosts[0].Send(ctx, 2, recovered); e != nil {
		t.Fatal(e)
	}
	select {
	case <-subs[1].Messages():
		t.Fatal("duplicate delivered twice")
	default:
	}
	old := m
	old.SessionID[0] ^= 1
	late, e := wire.NewFrame(old, wire.Data, 1, 2, 1, 4, []byte("late-old-session"), ids[0])
	if e != nil {
		t.Fatal(e)
	}
	short, stop := context.WithTimeout(ctx, 300*time.Millisecond)
	defer stop()
	if e = hosts[0].Send(short, 2, late); e == nil {
		t.Fatal("cross-session frame accepted")
	}
}

func TestT06BoundedFlood(t *testing.T) {
	requireNetwork(t)
	leakOptions := goleak.IgnoreCurrent()
	t.Cleanup(func() { goleak.VerifyNone(t, leakOptions) })
	m, _, ids := testkit.LocalNodes(t, 3)
	m.Limits.Inbox = 1
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var hosts []*Host
	var subs []*session.Subscription
	for i := 0; i < 3; i++ {
		router := session.NewRouter()
		sub, e := router.Subscribe(m, uint16(i+1))
		if e != nil {
			t.Fatal(e)
		}
		host, e := NewHost(ctx, ids[i], m, uint16(i+1), router, sub)
		if e != nil {
			t.Fatal(e)
		}
		hosts = append(hosts, host)
		subs = append(subs, sub)
		t.Cleanup(func() {
			closeCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			if e := host.Close(closeCtx); e != nil {
				t.Error(e)
			}
			router.Close()
		})
	}
	for _, host := range hosts {
		if e := host.DialPeers(ctx); e != nil {
			t.Fatal(e)
		}
	}
	first, e := wire.NewFrame(m, wire.Data, 1, 2, 1, 1, []byte("fill-bounded-inbox"), ids[0])
	if e != nil {
		t.Fatal(e)
	}
	if e = hosts[0].Send(ctx, 2, first); e != nil {
		t.Fatal(e)
	}
	next, e := wire.NewFrame(m, wire.Data, 1, 2, 1, 2, []byte("bounded-backpressure"), ids[0])
	if e != nil {
		t.Fatal(e)
	}
	short, stop := context.WithTimeout(ctx, 300*time.Millisecond)
	e = hosts[0].Send(short, 2, next)
	stop()
	if e == nil {
		t.Fatal("full queue silently acknowledged second frame")
	}
	if len(subs[1].Messages()) != 1 {
		t.Fatal("queue bound violated")
	}
	closeCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	for _, host := range hosts {
		if e = host.Close(closeCtx); e != nil {
			t.Fatal(e)
		}
		if host.ActiveTasks() != 0 {
			t.Fatal("queue backpressure prevented close")
		}
	}
}
