package tss_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	logging "github.com/ipfs/go-log/v2"
	libp2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/transport"
	ma "github.com/multiformats/go-multiaddr"
	"go.uber.org/goleak"
)

// A non-nil rejecting resolver prevents resolution before the address gater.
// This is a test fixture, not the future production transport implementation.
type admissionDNSResolver struct{ calls atomic.Int32 }

func (r *admissionDNSResolver) ResolveDNSAddr(context.Context, peer.ID, ma.Multiaddr, int, int) ([]ma.Multiaddr, error) {
	r.calls.Add(1)
	return nil, errors.New("DNS is disabled in P0 admission")
}

func (r *admissionDNSResolver) ResolveDNSComponent(context.Context, ma.Multiaddr, int) ([]ma.Multiaddr, error) {
	r.calls.Add(1)
	return nil, errors.New("DNS is disabled in P0 admission")
}

func TestAdmissionDNSAddressesCannotResolve(t *testing.T) {
	requireP2P(t)
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	key, _ := identity(t)
	addresses := []string{
		"/dns/example.invalid/tcp/1234",
		"/dns4/example.invalid/tcp/1234",
		"/dns6/example.invalid/tcp/1234",
		"/dnsaddr/example.invalid",
	}
	allowed := make([]peer.ID, len(addresses))
	for i := range allowed {
		_, allowed[i] = identity(t)
	}
	r := &admissionDNSResolver{}
	h := newHost(t, key, allowed, false, libp2p.MultiaddrResolver(r))
	defer h.Close()
	for i, address := range addresses {
		before := r.calls.Load()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		err := h.Connect(ctx, peer.AddrInfo{ID: allowed[i], Addrs: []ma.Multiaddr{ma.StringCast(address)}})
		cancel()
		if err == nil || r.calls.Load() <= before {
			t.Fatalf("rejecting resolver was bypassed: %s: %v", address, err)
		}
		t.Logf("rejected before external DNS: %s", address)
	}
}

// This checks the actual fixture registry, not just the advertised addresses.
// The production constructor must establish the same exclusions separately.
func TestAdmissionInactiveTransportsHaveNoDialer(t *testing.T) {
	requireP2P(t)
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	k, _ := identity(t)
	h := newHost(t, k, nil, false)
	defer h.Close()
	n, ok := h.Network().(interface {
		TransportForDialing(ma.Multiaddr) transport.Transport
	})
	if !ok {
		t.Fatal("transport registry cannot be inspected")
	}
	if n.TransportForDialing(ma.StringCast("/ip4/127.0.0.1/tcp/1234")) == nil {
		t.Fatal("positive control: TCP transport missing")
	}
	for _, address := range []string{
		"/ip4/127.0.0.1/udp/1234/quic-v1",
		"/ip4/127.0.0.1/udp/1234/quic-v1/webtransport",
		"/ip4/127.0.0.1/udp/1234/webrtc-direct",
		"/ip4/127.0.0.1/tcp/1234/ws",
		"/ip4/127.0.0.1/tcp/1234/tls/ws",
		"/ip4/127.0.0.1/tcp/1234/p2p-circuit",
	} {
		if n.TransportForDialing(ma.StringCast(address)) != nil {
			t.Fatalf("inactive transport registered for %s", address)
		}
		t.Logf("no dialer: %s", address)
	}
}

// P0 is run with the documented operator-controlled default logging settings.
// This does not assert safety for arbitrary custom environment configurations.
func TestAdmissionLoggingHasNoRemoteSink(t *testing.T) {
	requireP2P(t)
	c := logging.GetConfig()
	if c.URL != "" || c.File != "" {
		t.Fatal("P0 security review requires default local logging without custom sinks")
	}
	t.Log("logging URL and file inputs are empty; no remote URL source")
}
