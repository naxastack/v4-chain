// Package libp2p embeds the admitted TCP/Noise/yamux stack, not a node sidecar.
package libp2p

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/session"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	p2p "github.com/libp2p/go-libp2p"
	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/protocol"
	rcmgr "github.com/libp2p/go-libp2p/p2p/host/resource-manager"
	"github.com/libp2p/go-libp2p/p2p/muxer/yamux"
	"github.com/libp2p/go-libp2p/p2p/net/swarm"
	"github.com/libp2p/go-libp2p/p2p/security/noise"
	"github.com/libp2p/go-libp2p/p2p/transport/tcp"
	ma "github.com/multiformats/go-multiaddr"
)

type Host struct {
	gate          *gater
	h             host.Host
	rm            network.ResourceManager
	m             manifest.Manifest
	local         uint16
	id            *store.Identity
	router        *session.Router
	sub           *session.Subscription
	ctx           context.Context
	cancel        context.CancelFunc
	mu            sync.Mutex
	closed        bool
	tasks         sync.WaitGroup
	closeOnce     sync.Once
	closeErr      error
	ackSeq        atomic.Uint32
	activeTasks   atomic.Int32
	errors        chan error
	sendGates     map[uint16]chan struct{}
	dataProtocol  protocol.ID
	readyProtocol protocol.ID
}

// Assigned only by the explicitly tagged fault-test build, never by the CLI.
var observeFaultTestHost func(*Host)
var forgetFaultTestHost func(*Host)

func NewHost(ctx context.Context, id *store.Identity, m manifest.Manifest, local uint16, r *session.Router, sub *session.Subscription) (*Host, error) {
	if id == nil || r == nil || sub == nil {
		return nil, tss.ErrConfig
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := m.ValidateTransport(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, tss.ErrConfig
	}
	m, err = manifest.Decode(raw)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := m.ValidateTransport(); err != nil {
		return nil, err
	}
	member, ok := m.Route(local)
	d := id.Descriptor()
	if !ok || !member.SameIdentity(d.PeerID, d.IdentityPublic[:]) {
		return nil, tss.ErrAuth
	}
	rm, err := newResourceManager()
	if err != nil {
		return nil, err
	}
	owned, cancel := context.WithCancel(ctx)
	w := &Host{rm: rm, m: m, local: local, id: id, router: r, sub: sub, ctx: owned, cancel: cancel, errors: make(chan error, 1), sendGates: map[uint16]chan struct{}{}}
	w.gate = newGater(m, local)
	for _, role := range m.Participants {
		if role.RouteSlot != local {
			w.sendGates[role.RouteSlot] = make(chan struct{}, 1)
		}
	}
	h, err := p2p.New(p2p.NoTransports, p2p.Transport(tcp.NewTCPTransport), p2p.Security(noise.ID, noise.New), p2p.Muxer(yamux.ID, yamux.DefaultTransport), p2p.Identity(id.Libp2pKey()), p2p.ListenAddrStrings(member.Addresses...), p2p.ConnectionGater(w.gate), p2p.MultiaddrResolver(rejectDNSResolver{}), p2p.ResourceManager(rm), p2p.DisableRelay(), p2p.DisableMetrics())
	if err != nil {
		cancel()
		return nil, errors.Join(err, rm.Close())
	}
	w.h = h
	if len(h.Addrs()) != 1 || h.Addrs()[0].String() != member.Addresses[0] {
		h.Close()
		cancel()
		rm.Close()
		return nil, tss.ErrConfig
	}
	w.dataProtocol = protocol.ID(tss.TransportProtocolID)
	if m.Operation == manifest.Sign {
		digest, err := m.Digest()
		if err != nil {
			h.Close()
			cancel()
			rm.Close()
			return nil, err
		}
		// Adjacent input sessions reuse the same approved listener and identity.
		// Negotiation must select the actual session before any SDK frame is
		// delivered; a TCP/Noise connection alone may still reach the old host.
		w.dataProtocol += protocol.ID("/sign/" + hex.EncodeToString(digest[:]))
		w.readyProtocol = w.dataProtocol + "/ready"
		h.SetStreamHandler(w.readyProtocol, w.handleReady)
	}
	h.SetStreamHandler(w.dataProtocol, w.handle)
	if observeFaultTestHost != nil {
		observeFaultTestHost(w)
	}
	return w, nil
}
func newResourceManager() (network.ResourceManager, error) {
	system := rcmgr.ResourceLimits{Conns: 20, ConnsInbound: 20, ConnsOutbound: 20, Streams: 40, StreamsInbound: 40, StreamsOutbound: 40, FD: 20, Memory: 64 << 20}
	per := rcmgr.ResourceLimits{Conns: 2, ConnsInbound: 2, ConnsOutbound: 2, Streams: 2, StreamsInbound: 2, StreamsOutbound: 2, FD: 2, Memory: 8 << 20}
	partial := rcmgr.PartialLimitConfig{System: system, Transient: system, AllowlistedSystem: system, AllowlistedTransient: system, PeerDefault: per, ProtocolPeerDefault: per, ServicePeerDefault: per, ProtocolDefault: system, ServiceDefault: system, Conn: per, Stream: per}
	return rcmgr.NewResourceManager(rcmgr.NewFixedLimiter(partial.Build(rcmgr.DefaultLimits.AutoScale())))
}
func (w *Host) begin() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return false
	}
	w.tasks.Add(1)
	w.activeTasks.Add(1)
	return true
}
func (w *Host) end()               { w.activeTasks.Add(-1); w.tasks.Done() }
func (w *Host) ActiveTasks() int32 { return w.activeTasks.Load() }

// WaitIdle drains already accepted inbound frames, including their ACK writes.
// A protocol can finish as soon as Accept queues its last frame, before the
// handler acknowledges it. Cancelling the host at that instant resets the
// peer's final send. The caller must already have drained its outgoing jobs.
func (w *Host) WaitIdle(ctx context.Context) error {
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for w.ActiveTasks() != 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-w.ctx.Done():
			return w.ctx.Err()
		case <-ticker.C:
		}
	}
	return nil
}
func (w *Host) NetworkCounts() (int, int) {
	connections := w.h.Network().Conns()
	streams := 0
	for _, c := range connections {
		streams += len(c.GetStreams())
	}
	return len(connections), streams
}
func (w *Host) Errors() <-chan error { return w.errors }
func (w *Host) report(err error) {
	if err == nil || w.ctx.Err() != nil {
		return
	}
	select {
	case w.errors <- err:
	default:
	}
}
func (w *Host) checkStack(c network.Conn) error {
	s := c.ConnState()
	if s.Security != protocol.ID(noise.ID) || s.StreamMultiplexer != protocol.ID(yamux.ID) || s.Transport != "tcp" {
		return tss.ErrAuth
	}
	return nil
}

// Multistream negotiation of a manifest-bound protocol establishes readiness.
// No SDK payload, nonce or state transition is accepted on this stream.
func (w *Host) handleReady(s network.Stream) {
	if !w.begin() {
		s.Reset()
		return
	}
	defer w.end()
	defer s.Close()
	if err := w.checkStack(s.Conn()); err != nil {
		s.Reset()
		w.report(err)
	}
}
func (w *Host) handle(s network.Stream) {
	if !w.begin() {
		s.Reset()
		return
	}
	defer w.end()
	defer s.Close()
	stop := context.AfterFunc(w.ctx, func() { s.Reset() })
	defer stop()
	_ = s.SetDeadline(time.Now().Add(time.Duration(w.m.Limits.IOMS) * time.Millisecond))
	if err := w.checkStack(s.Conn()); err != nil {
		s.Reset()
		w.report(err)
		return
	}
	f, err := wire.ReadFrame(w.ctx, s, s.Conn().RemotePeer().String(), w.router)
	if err != nil {
		s.Reset()
		w.report(err)
		return
	}
	if f.Header.Kind == wire.Ack {
		s.Reset()
		w.report(tss.ErrProtocol)
		return
	}
	if _, err := w.sub.Accept(w.ctx, f); err != nil {
		s.Reset()
		w.report(err)
		return
	}
	if f.Header.Kind == wire.Data || f.Header.Kind == wire.Certificate {
		hash := f.Hash()
		ack, err := wire.NewFrame(w.m, wire.Ack, w.local, f.Header.SenderSlot, f.Header.Phase, w.ackSeq.Add(1), hash[:], w.id)
		if err == nil {
			var raw []byte
			raw, err = ack.Bytes()
			if err == nil {
				err = w.sub.ReserveEgress(s.Conn().RemotePeer().String(), uint32(len(raw)-4))
			}
			if err == nil {
				err = writeAll(s, raw)
			}
		}
		if err != nil {
			s.Reset()
			w.report(err)
		}
	}
}
func writeAll(w io.Writer, b []byte) error {
	for len(b) > 0 {
		n, err := w.Write(b)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}
func (w *Host) DialPeers(ctx context.Context) error {
	if !w.begin() {
		return tss.ErrProtocol
	}
	defer w.end()
	owned, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(w.ctx, cancel)
	defer stop()
	ctx = owned
	var wg sync.WaitGroup
	errs := make(chan error, len(w.m.Participants))
	for _, role := range w.m.Participants {
		if role.RouteSlot == w.local {
			continue
		}
		member, _ := w.m.Route(role.RouteSlot)
		wg.Add(1)
		go func() {
			defer wg.Done()
			dialCtx, cancel := context.WithTimeout(ctx, time.Duration(w.m.Limits.DialMS)*time.Millisecond)
			defer cancel()
			var last error
			id, err := peer.Decode(member.PeerID)
			if err != nil {
				errs <- tss.ErrConfig
				return
			}
			a, err := ma.NewMultiaddr(member.Addresses[0])
			if err != nil {
				errs <- tss.ErrConfig
				return
			}
			for attempt := 0; attempt < 100; attempt++ {
				if err := dialCtx.Err(); err != nil {
					errs <- errors.Join(err, last)
					return
				}
				last = w.h.Connect(dialCtx, peer.AddrInfo{ID: id, Addrs: []ma.Multiaddr{a}})
				if last == nil && w.readyProtocol != "" {
					var stream network.Stream
					stream, last = w.h.NewStream(dialCtx, id, w.readyProtocol)
					if last == nil {
						last = stream.Close()
					}
				}
				if last == nil {
					return
				}
				// The upstream initial backoff is as long as our entire dial budget.
				// Retry only this manifest-approved literal peer/address during bounded
				// startup. Never clear backoff for discovered or peer-supplied targets.
				if errors.Is(last, swarm.ErrDialBackoff) {
					if sw, ok := w.h.Network().(interface{ Backoff() *swarm.DialBackoff }); ok {
						sw.Backoff().Clear(id)
					}
				}
				timer := time.NewTimer(50 * time.Millisecond)
				select {
				case <-dialCtx.Done():
					timer.Stop()
					errs <- dialCtx.Err()
					return
				case <-timer.C:
				}
			}
			errs <- errors.Join(tss.ErrProtocol, last)
		}()
	}
	wg.Wait()
	close(errs)
	var err error
	for e := range errs {
		err = errors.Join(err, e)
	}
	return err
}
func (w *Host) Send(ctx context.Context, target uint16, f wire.Frame) error {
	if !w.begin() {
		return tss.ErrProtocol
	}
	defer w.end()
	member, ok := w.m.Route(target)
	gate := w.sendGates[target]
	if !ok || target == w.local || gate == nil || f.Header.SenderSlot != w.local {
		return tss.ErrConfig
	}
	select {
	case gate <- struct{}{}:
		defer func() { <-gate }()
	case <-ctx.Done():
		return ctx.Err()
	case <-w.ctx.Done():
		return w.ctx.Err()
	}
	peerID, err := peer.Decode(member.PeerID)
	if err != nil {
		return tss.ErrConfig
	}
	raw, err := f.Bytes()
	if err != nil {
		return err
	}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := w.ctx.Err(); err != nil {
			return err
		}
		if err := w.sub.ReserveEgress(member.PeerID, uint32(len(raw)-4)); err != nil {
			return err
		}
		last = w.sendOnce(ctx, peerID, f, raw)
		if last == nil {
			return nil
		}
		if errors.Is(last, tss.ErrAuth) || errors.Is(last, tss.ErrProtocol) || errors.Is(last, tss.ErrResource) {
			return last
		}
		timer := time.NewTimer(25 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return last
}
func (w *Host) sendOnce(ctx context.Context, id peer.ID, f wire.Frame, raw []byte) error {
	op, cancel := context.WithTimeout(ctx, time.Duration(w.m.Limits.IOMS)*time.Millisecond)
	defer cancel()
	s, err := w.h.NewStream(op, id, w.dataProtocol)
	if err != nil {
		return err
	}
	defer s.Close()
	stop := context.AfterFunc(op, func() { s.Reset() })
	defer stop()
	_ = s.SetDeadline(time.Now().Add(time.Duration(w.m.Limits.IOMS) * time.Millisecond))
	if err := w.checkStack(s.Conn()); err != nil {
		s.Reset()
		return err
	}
	if err := writeAll(s, raw); err != nil {
		s.Reset()
		return err
	}
	if err := s.CloseWrite(); err != nil {
		return err
	}
	if f.Header.Kind == wire.Data || f.Header.Kind == wire.Certificate {
		ack, err := wire.ReadFrame(op, s, id.String(), w.router)
		if err != nil {
			s.Reset()
			return err
		}
		hash := f.Hash()
		if ack.Header.Kind != wire.Ack || ack.Header.RecipientSlot != w.local || ack.Header.Phase != f.Header.Phase || string(ack.Payload) != string(hash[:]) {
			return tss.ErrProtocol
		}
	}
	return nil
}
func (w *Host) Close(ctx context.Context) error {
	w.closeOnce.Do(func() {
		if forgetFaultTestHost != nil {
			forgetFaultTestHost(w)
		}
		w.mu.Lock()
		w.closed = true
		w.mu.Unlock()
		w.cancel()
		w.h.RemoveStreamHandler(w.dataProtocol)
		if w.readyProtocol != "" {
			w.h.RemoveStreamHandler(w.readyProtocol)
		}
		closed := make(chan error, 1)
		go func() { err := w.h.Close(); w.tasks.Wait(); closed <- errors.Join(err, w.rm.Close()) }()
		select {
		case w.closeErr = <-closed:
		case <-ctx.Done():
			w.closeErr = errors.Join(tss.ErrResource, ctx.Err())
		}
	})
	return w.closeErr
}
