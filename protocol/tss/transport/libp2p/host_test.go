package libp2p

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/dydxprotocol/v4-chain/protocol/tss/internal/testkit"
	"github.com/dydxprotocol/v4-chain/protocol/tss/session"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	ma "github.com/multiformats/go-multiaddr"
	"go.uber.org/goleak"
)

func requireNetwork(t *testing.T) {
	t.Helper()
	if os.Getenv("NAXA_TSS_P2P_INTEGRATION") != "1" {
		t.Skip("explicit loopback integration required")
	}
}
func TestEmbeddedHostPrivateStreamAndClose(t *testing.T) {
	requireNetwork(t)
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	m, _, ids := testkit.LocalNodes(t, 3)
	routers := make([]*session.Router, 3)
	subs := make([]*session.Subscription, 3)
	hosts := make([]*Host, 3)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for i := range hosts {
		r := session.NewRouter()
		routers[i] = r
		s, e := r.Subscribe(m, uint16(i+1))
		if e != nil {
			t.Fatal(e)
		}
		subs[i] = s
		h, e := NewHost(ctx, ids[i], m, uint16(i+1), r, s)
		if e != nil {
			t.Fatal(e)
		}
		hosts[i] = h
		t.Cleanup(func() {
			c, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			if e := h.Close(c); e != nil {
				t.Error(e)
			}
			r.Close()
		})
	}
	if e := hosts[0].DialPeers(ctx); e != nil {
		t.Fatal(e)
	}
	f, e := wire.NewFrame(m, wire.Data, 1, 2, 1, 1, []byte("private-test-only"), ids[0])
	if e != nil {
		t.Fatal(e)
	}
	if e := hosts[0].Send(ctx, 2, f); e != nil {
		t.Fatal(e)
	}
	select {
	case got := <-subs[1].Messages():
		if string(got.Payload) != "private-test-only" {
			t.Fatal("body mismatch")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case <-subs[2].Messages():
		t.Fatal("private bytes reached third party")
	default:
	}
	for _, h := range hosts {
		closeCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		if e := h.Close(closeCtx); e != nil {
			t.Fatal(e)
		}
		if e := h.Close(closeCtx); e != nil {
			t.Fatal(e)
		}
		stop()
	}
	for _, r := range routers {
		r.Close()
	}
}
func TestManifestGaterAndRejectingResolver(t *testing.T) {
	m, _ := testkit.Fixture(t, 3)
	g := newGater(m, 1)
	id := m.Next.Members[1].PeerID
	_ = id
	for _, address := range []string{"/dns4/example.invalid/tcp/1", "/ip4/192.0.2.1/tcp/1", "/ip4/127.0.0.1/udp/1/quic-v1"} {
		if g.InterceptAddrDial("unknown", ma.StringCast(address)) {
			t.Fatal("unapproved address accepted")
		}
	}
	r := rejectDNSResolver{}
	if _, e := r.ResolveDNSComponent(context.Background(), ma.StringCast("/dns4/example.invalid/tcp/1"), 1); e != ErrDNSDisabled {
		t.Fatal("DNS fallback")
	}
}
func TestHostCanDialLateStartingApprovedPeers(t *testing.T) {
	requireNetwork(t)
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	m, _, ids := testkit.LocalNodes(t, 3)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	create := func(i int) *Host {
		r := session.NewRouter()
		s, e := r.Subscribe(m, uint16(i+1))
		if e != nil {
			t.Fatal(e)
		}
		h, e := NewHost(ctx, ids[i], m, uint16(i+1), r, s)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() {
			c, stop := context.WithTimeout(context.Background(), 5*time.Second)
			defer stop()
			h.Close(c)
			r.Close()
		})
		return h
	}
	a := create(0)
	result := make(chan error, 1)
	go func() { result <- a.DialPeers(ctx) }()
	time.Sleep(150 * time.Millisecond)
	b, c := create(1), create(2)
	select {
	case e := <-result:
		if e != nil {
			t.Errorf("approved delayed peers failed within budget: %v", e)
		}
	case <-ctx.Done():
		t.Error(ctx.Err())
	}
	for _, h := range []*Host{a, b, c} {
		closeCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		if e := h.Close(closeCtx); e != nil {
			t.Error(e)
		}
		stop()
	}
}
