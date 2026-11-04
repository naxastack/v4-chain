// Package session restricts authenticated frames to one bounded live ceremony.
// Budget reservation and cancellable delivery are adapted from THORChain's
// MessageSubscription. See third_party/thornode/SOURCE.md and LICENSE.
package session

import (
	"context"
	"encoding/json"
	"sync"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
)

type Router struct {
	mu     sync.Mutex
	subs   map[[32]byte]*Subscription
	closed bool
}

func NewRouter() *Router { return &Router{subs: make(map[[32]byte]*Subscription)} }

type Counters struct {
	IngressBytes, EgressBytes uint64
	Frames                    uint32
}
type Subscription struct {
	router     *Router
	m          manifest.Manifest
	hash       [32]byte
	local      uint16
	mu         sync.Mutex
	queue      chan wire.Frame
	done       chan struct{}
	once       sync.Once
	counts     Counters
	peerCounts map[string]uint32
	seen       map[logicalKey][32]byte
}
type logicalKey struct {
	sender, phase uint16
	kind          wire.Kind
	seq           uint32
}
type permit struct {
	sub    *Subscription
	header wire.Header
	pub    [32]byte
}

func (p *permit) PublicKey() [32]byte { return p.pub }
func (p *permit) Recheck() error      { return p.sub.permits(p.header) }
func (r *Router) Subscribe(m manifest.Manifest, local uint16) (*Subscription, error) {
	if err := m.ValidateTransport(); err != nil {
		return nil, err
	}
	if _, ok := m.Route(local); !ok {
		return nil, tss.ErrConfig
	}
	// Freeze caller-owned slices; later mutations cannot change authorization.
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, tss.ErrConfig
	}
	m, err = manifest.Decode(raw)
	if err != nil {
		return nil, err
	}
	hash, err := m.Digest()
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || len(r.subs) != 0 {
		return nil, tss.ErrReplay
	}
	s := &Subscription{router: r, m: m, hash: hash, local: local, queue: make(chan wire.Frame, m.Limits.Inbox), done: make(chan struct{}), peerCounts: map[string]uint32{}, seen: map[logicalKey][32]byte{}}
	r.subs[m.SessionID] = s
	return s, nil
}
func (r *Router) lookup(h wire.Header) *Subscription {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.subs[h.SessionID]
	if r.closed || s == nil || s.hash != h.ManifestHash || s.m.NetworkID != h.NetworkID {
		return nil
	}
	return s
}
func (s *Subscription) permits(h wire.Header) error {
	if s.router.lookup(h) != s {
		return tss.ErrProtocol
	}
	select {
	case <-s.done:
		return tss.ErrProtocol
	default:
	}
	if h.RecipientSlot != 0 && h.RecipientSlot != s.local {
		return tss.ErrAuth
	}
	if _, ok := s.m.Route(h.SenderSlot); !ok {
		return tss.ErrAuth
	}
	return h.Validate()
}
func (s *Subscription) reserve(peer string, size uint32, out bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	select {
	case <-s.done:
		return tss.ErrProtocol
	default:
	}
	if size < wire.MinFrameBytes || size > s.m.Limits.MaxFrameBytes {
		return tss.ErrResource
	}
	l := s.m.Limits
	current, maximum := s.counts.IngressBytes, l.IngressBytes
	if out {
		current, maximum = s.counts.EgressBytes, l.EgressBytes
	}
	if s.counts.Frames >= l.SessionFrames || s.peerCounts[peer] >= l.PeerFrames || current > maximum || uint64(size) > maximum-current {
		return tss.ErrResource
	}
	s.counts.Frames++
	s.peerCounts[peer]++
	if out {
		s.counts.EgressBytes += uint64(size)
	} else {
		s.counts.IngressBytes += uint64(size)
	}
	return nil
}
func (r *Router) Reserve(auth string, h wire.Header, size uint32) (wire.Permit, error) {
	s := r.lookup(h)
	if s == nil {
		return nil, tss.ErrProtocol
	}
	if err := s.permits(h); err != nil {
		return nil, err
	}
	member, ok := s.m.Route(h.SenderSlot)
	if !ok || member.PeerID != auth || h.SenderSlot == s.local {
		return nil, tss.ErrAuth
	}
	if err := s.reserve(auth, size, false); err != nil {
		return nil, err
	}
	return &permit{s, h, member.IdentityPublic}, nil
}
func (s *Subscription) ReserveEgress(peer string, size uint32) error {
	return s.reserve(peer, size, true)
}
func (s *Subscription) Messages() <-chan wire.Frame { return s.queue }
func (s *Subscription) Snapshot() Counters          { s.mu.Lock(); defer s.mu.Unlock(); return s.counts }
func (s *Subscription) Accept(ctx context.Context, f wire.Frame) (bool, error) {
	if err := s.permits(f.Header); err != nil {
		return false, err
	}
	member, _ := s.m.Route(f.Header.SenderSlot)
	if err := f.Verify(member.IdentityPublic); err != nil {
		return false, err
	}
	key := logicalKey{f.Header.SenderSlot, f.Header.Phase, f.Header.Kind, f.Header.Sequence}
	digest := f.Hash()
	s.mu.Lock()
	if old, ok := s.seen[key]; ok {
		s.mu.Unlock()
		if old != digest {
			return false, tss.ErrConflict
		}
		return false, nil
	}
	if uint32(len(s.seen)) >= s.m.Limits.SessionFrames {
		s.mu.Unlock()
		return false, tss.ErrResource
	}
	s.seen[key] = digest
	s.mu.Unlock()
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case <-s.done:
		return false, tss.ErrProtocol
	default:
	}
	select {
	case s.queue <- f:
		return true, nil
	case <-ctx.Done():
		return false, ctx.Err()
	case <-s.done:
		return false, tss.ErrProtocol
	}
}
func (r *Router) Unsubscribe(id [32]byte) {
	r.mu.Lock()
	s := r.subs[id]
	delete(r.subs, id)
	r.mu.Unlock()
	if s != nil {
		s.once.Do(func() { close(s.done) })
	}
}
func (r *Router) Close() {
	r.mu.Lock()
	r.closed = true
	all := r.subs
	r.subs = map[[32]byte]*Subscription{}
	r.mu.Unlock()
	for _, s := range all {
		s.once.Do(func() { close(s.done) })
	}
}
