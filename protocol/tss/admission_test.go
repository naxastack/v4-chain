package tss_test

import (
	"context"
	"crypto/rand"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	libp2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/control"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	rcmgr "github.com/libp2p/go-libp2p/p2p/host/resource-manager"
	"github.com/libp2p/go-libp2p/p2p/muxer/yamux"
	"github.com/libp2p/go-libp2p/p2p/security/noise"
	libtls "github.com/libp2p/go-libp2p/p2p/security/tls"
	"github.com/libp2p/go-libp2p/p2p/transport/tcp"
	ma "github.com/multiformats/go-multiaddr"
	bolt "go.etcd.io/bbolt"
	"go.uber.org/goleak"
)

// All host constructors and fault helpers in this file are test fixtures only.
// No application host, worker, router, DKG or signing implementation exists yet.
func requireP2P(t *testing.T) {
	t.Helper()
	if os.Getenv("NAXA_TSS_P2P_ADMISSION") != "1" {
		t.Skip("set NAXA_TSS_P2P_ADMISSION=1 for explicit loopback admission")
	}
}

func identity(t *testing.T) (crypto.PrivKey, peer.ID) {
	t.Helper()
	k, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id, err := peer.IDFromPrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return k, id
}

type admissionGater struct{ allowed map[peer.ID]bool }

func loopbackTCP(a ma.Multiaddr) bool {
	p := a.Protocols()
	if len(p) != 2 || p[0].Code != ma.P_IP4 || p[1].Code != ma.P_TCP {
		return false
	}
	ip, e := a.ValueForProtocol(ma.P_IP4)
	port, e2 := a.ValueForProtocol(ma.P_TCP)
	n, e3 := strconv.Atoi(port)
	return e == nil && e2 == nil && e3 == nil && net.ParseIP(ip).IsLoopback() && n > 0 && n <= 65535
}

func (g *admissionGater) InterceptPeerDial(p peer.ID) bool { return g.allowed[p] }
func (g *admissionGater) InterceptAddrDial(p peer.ID, a ma.Multiaddr) bool {
	return g.allowed[p] && loopbackTCP(a)
}
func (g *admissionGater) InterceptAccept(c network.ConnMultiaddrs) bool {
	return loopbackTCP(c.LocalMultiaddr()) && loopbackTCP(c.RemoteMultiaddr())
}
func (g *admissionGater) InterceptSecured(_ network.Direction, p peer.ID, c network.ConnMultiaddrs) bool {
	return g.allowed[p] && g.InterceptAccept(c)
}
func (g *admissionGater) InterceptUpgraded(c network.Conn) (bool, control.DisconnectReason) {
	return g.allowed[c.RemotePeer()] && g.InterceptAccept(c), 0
}

func resourceManager(t *testing.T) network.ResourceManager {
	t.Helper()
	system := rcmgr.ResourceLimits{Conns: 20, ConnsInbound: 20, ConnsOutbound: 20, Streams: 40, StreamsInbound: 40, StreamsOutbound: 40, FD: 20, Memory: 64 << 20}
	peerLimits := rcmgr.ResourceLimits{Conns: 2, ConnsInbound: 2, ConnsOutbound: 2, Streams: 2, StreamsInbound: 2, StreamsOutbound: 2, FD: 2, Memory: 8 << 20}
	partial := rcmgr.PartialLimitConfig{
		System: system, Transient: system, AllowlistedSystem: system, AllowlistedTransient: system,
		PeerDefault: peerLimits, ProtocolPeerDefault: peerLimits, ServicePeerDefault: peerLimits,
		ProtocolDefault: system, ServiceDefault: system, Conn: peerLimits, Stream: peerLimits,
	}
	r, err := rcmgr.NewResourceManager(rcmgr.NewFixedLimiter(partial.Build(rcmgr.DefaultLimits.AutoScale())))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	})
	return r
}

func newHost(t *testing.T, key crypto.PrivKey, allowed []peer.ID, tlsOnly bool, extra ...libp2p.Option) host.Host {
	t.Helper()
	g := &admissionGater{allowed: make(map[peer.ID]bool, len(allowed))}
	for _, id := range allowed {
		g.allowed[id] = true
	}
	opts := []libp2p.Option{
		libp2p.NoTransports, libp2p.Transport(tcp.NewTCPTransport),
		libp2p.Muxer(yamux.ID, yamux.DefaultTransport), libp2p.Identity(key),
		libp2p.ListenAddrStrings("/ip4/127.0.0.1/tcp/0"),
		libp2p.ConnectionGater(g), libp2p.ResourceManager(resourceManager(t)),
		libp2p.DisableRelay(), libp2p.DisableMetrics(),
		libp2p.MultiaddrResolver(&admissionDNSResolver{}),
	}
	if tlsOnly {
		opts = append(opts, libp2p.Security(libtls.ID, libtls.New))
	} else {
		opts = append(opts, libp2p.Security(noise.ID, noise.New))
	}
	opts = append(opts, extra...)
	h, err := libp2p.New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.Close(); err != nil {
			t.Error(err)
		}
	})
	if len(h.Addrs()) != 1 || !loopbackTCP(h.Addrs()[0]) {
		t.Fatalf("unexpected listeners: %v", h.Addrs())
	}
	return h
}

func TestDependencyAPI(t *testing.T) {
	var _ libp2p.Option = libp2p.NoTransports
	var _ libp2p.Option = libp2p.DisableRelay()
	_ = noise.New
	_ = tcp.NewTCPTransport
	_ = bolt.Options{NoSync: false}
	if tss.TransportProtocolID != "/naxa/tss/1.0.0" {
		t.Fatal("unexpected protocol contract")
	}
}

func TestAdmissionRejectsNonLoopbackAndUnknownPeer(t *testing.T) {
	_, id := identity(t)
	g := &admissionGater{allowed: map[peer.ID]bool{id: true}}
	for _, text := range []string{"/ip4/192.0.2.1/tcp/1234", "/ip4/0.0.0.0/tcp/1", "/ip4/127.0.0.1/udp/1234/quic-v1", "/dns4/localhost/tcp/1234", "/ip4/127.0.0.1/tcp/0"} {
		if g.InterceptAddrDial(id, ma.StringCast(text)) {
			t.Fatal("unsafe address accepted", text)
		}
	}
	_, stranger := identity(t)
	if g.InterceptPeerDial(stranger) || g.InterceptAddrDial(stranger, ma.StringCast("/ip4/127.0.0.1/tcp/1234")) {
		t.Fatal("unknown peer accepted")
	}
}

func TestAdmissionResourceLimitsAreEnforced(t *testing.T) {
	r := resourceManager(t)
	_, id := identity(t)
	for i := 0; i < 2; i++ {
		s, e := r.OpenStream(id, network.DirOutbound)
		if e != nil {
			t.Fatal(e)
		}
		defer s.Done()
	}
	s, e := r.OpenStream(id, network.DirOutbound)
	if e == nil {
		s.Done()
		t.Fatal("third peer stream exceeded fixed limit")
	}
}

func TestAdmissionDurableBbolt(t *testing.T) {
	p := filepath.Join(t.TempDir(), "admission.db")
	db, e := bolt.Open(p, 0600, &bolt.Options{NoSync: false, Timeout: 100 * time.Millisecond})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if db != nil {
			db.Close()
		}
	})
	if db.NoSync {
		t.Fatal("durability disabled")
	}
	if e = db.Update(func(tx *bolt.Tx) error {
		b, e := tx.CreateBucketIfNotExists([]byte("public"))
		if e != nil {
			return e
		}
		return b.Put([]byte("session"), []byte("terminal"))
	}); e != nil {
		t.Fatal(e)
	}
	other, e := bolt.Open(p, 0600, &bolt.Options{Timeout: 30 * time.Millisecond})
	if e == nil {
		other.Close()
		t.Fatal("exclusive lock bypassed")
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	db, e = bolt.Open(p, 0600, &bolt.Options{NoSync: false, Timeout: 100 * time.Millisecond})
	if e != nil {
		t.Fatal(e)
	}
	if e = db.View(func(tx *bolt.Tx) error {
		if string(tx.Bucket([]byte("public")).Get([]byte("session"))) != "terminal" {
			t.Fatal("committed value lost")
		}
		return nil
	}); e != nil {
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	bad := filepath.Join(t.TempDir(), "corrupt.db")
	if e = os.WriteFile(bad, make([]byte, 8192), 0600); e != nil {
		t.Fatal(e)
	}
	broken, e := bolt.Open(bad, 0600, &bolt.Options{Timeout: 100 * time.Millisecond})
	if e == nil {
		broken.Close()
		t.Fatal("corrupt database accepted")
	}
}

func TestAdmissionLoopbackNoiseRoundTrip(t *testing.T) {
	requireP2P(t)
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	ka, a := identity(t)
	kb, b := identity(t)
	ha := newHost(t, ka, []peer.ID{b}, false)
	hb := newHost(t, kb, []peer.ID{a}, false)
	defer ha.Close()
	defer hb.Close()
	pid := protocol.ID(tss.TransportProtocolID)
	errCh := make(chan error, 1)
	hb.SetStreamHandler(pid, func(s network.Stream) {
		defer s.Close()
		s.SetDeadline(time.Now().Add(2 * time.Second))
		buf := make([]byte, 8)
		_, e := io.ReadFull(s, buf)
		if e == nil {
			_, e = s.Write(buf)
		}
		errCh <- e
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if e := ha.Connect(ctx, peer.AddrInfo{ID: b, Addrs: hb.Addrs()}); e != nil {
		t.Fatal(e)
	}
	s, e := ha.NewStream(ctx, b, pid)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	s.SetDeadline(time.Now().Add(2 * time.Second))
	if _, e = s.Write([]byte("P0-PROBE")); e != nil {
		t.Fatal(e)
	}
	buf := make([]byte, 8)
	if _, e = io.ReadFull(s, buf); e != nil || string(buf) != "P0-PROBE" {
		t.Fatalf("roundtrip: %q %v", buf, e)
	}
	select {
	case e = <-errCh:
		if e != nil {
			t.Fatal(e)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	st := s.Conn().ConnState()
	if st.Security != protocol.ID(noise.ID) || st.StreamMultiplexer != protocol.ID(yamux.ID) || st.Transport != "tcp" {
		t.Fatalf("unexpected negotiated stack: %+v", st)
	}
	if s.Conn().RemotePeer() != b || s.Conn().LocalPeer() != a {
		t.Fatal("identity mismatch")
	}
	canceled, stop := context.WithCancel(context.Background())
	stop()
	cs, e := ha.NewStream(canceled, b, pid)
	if e == nil {
		cs.Close()
		t.Fatal("canceled operation succeeded")
	}
	t.Logf("authenticated TCP/Noise/yamux, bounded roundtrip and cancellation passed")
}

func TestAdmissionUnauthorizedAndWrongIdentity(t *testing.T) {
	requireP2P(t)
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	ka, a := identity(t)
	_, b := identity(t)
	kc, _ := identity(t)
	ha := newHost(t, ka, []peer.ID{b}, false)
	hc := newHost(t, kc, []peer.ID{a}, false)
	defer ha.Close()
	defer hc.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// C is not in A's admission set. A direct stream must not succeed.
	hc.Peerstore().AddAddrs(a, ha.Addrs(), time.Minute)
	s, e := hc.NewStream(ctx, a, protocol.ID(tss.TransportProtocolID))
	if e == nil {
		s.Close()
		t.Fatal("unknown identity received a stream")
	}
	// A is allowed to dial B but C's key cannot impersonate B at C's address.
	if e = ha.Connect(ctx, peer.AddrInfo{ID: b, Addrs: hc.Addrs()}); e == nil {
		t.Fatal("wrong key authenticated as allowed peer")
	}
}

func TestAdmissionTLSOnlyPeerIsRejected(t *testing.T) {
	requireP2P(t)
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	ka, a := identity(t)
	kb, b := identity(t)
	ha := newHost(t, ka, []peer.ID{b}, false)
	hb := newHost(t, kb, []peer.ID{a}, true)
	defer ha.Close()
	defer hb.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if e := ha.Connect(ctx, peer.AddrInfo{ID: b, Addrs: hb.Addrs()}); e == nil {
		t.Fatal("unexpected TLS fallback")
	}
}

func TestAdmissionRepeatedCloseReleasesListeners(t *testing.T) {
	requireP2P(t)
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	before, e := os.ReadDir("/proc/self/fd")
	if e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 3; i++ {
		k, _ := identity(t)
		h := newHost(t, k, nil, false)
		a := h.Addrs()[0]
		if e := h.Close(); e != nil {
			t.Fatal(e)
		}
		if e := h.Close(); e != nil {
			t.Fatal(e)
		}
		port, _ := a.ValueForProtocol(ma.P_TCP)
		c, e := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", port), 100*time.Millisecond)
		if e == nil {
			c.Close()
			t.Fatal("listener survived close")
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		after, e := os.ReadDir("/proc/self/fd")
		if e != nil {
			t.Fatal(e)
		}
		if len(after) <= len(before) {
			t.Logf("file descriptors before=%d after=%d", len(before), len(after))
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("file descriptors not released: before=%d after=%d", len(before), len(after))
		}
		time.Sleep(10 * time.Millisecond)
	}
}
