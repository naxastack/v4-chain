package libp2p

import (
	"context"
	"errors"
	"sync/atomic"

	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/libp2p/go-libp2p/core/control"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
)

var ErrDNSDisabled = errors.New("DNS disabled for literal-address TSS transport")

type rejectDNSResolver struct{}

func (rejectDNSResolver) ResolveDNSAddr(context.Context, peer.ID, ma.Multiaddr, int, int) ([]ma.Multiaddr, error) {
	return nil, ErrDNSDisabled
}
func (rejectDNSResolver) ResolveDNSComponent(context.Context, ma.Multiaddr, int) ([]ma.Multiaddr, error) {
	return nil, ErrDNSDisabled
}

type gater struct {
	// Package-private fault gate; false for every ordinary host.
	blocked atomic.Bool
	allowed map[peer.ID]string
	listen  string
}

func newGater(m manifest.Manifest, local uint16) *gater {
	g := &gater{allowed: map[peer.ID]string{}}
	me, _ := m.Route(local)
	g.listen = me.Addresses[0]
	for _, role := range m.Participants {
		if role.RouteSlot == local {
			continue
		}
		member, _ := m.Route(role.RouteSlot)
		id, _ := peer.Decode(member.PeerID)
		g.allowed[id] = member.Addresses[0]
	}
	return g
}
func (g *gater) InterceptPeerDial(id peer.ID) bool {
	if g.blocked.Load() {
		return false
	}
	_, ok := g.allowed[id]
	return ok
}
func (g *gater) InterceptAddrDial(id peer.ID, a ma.Multiaddr) bool {
	return g.InterceptPeerDial(id) && g.allowed[id] == a.String() && manifest.ValidateAddress(a.String()) == nil
}
func (g *gater) InterceptAccept(c network.ConnMultiaddrs) bool {
	return !g.blocked.Load() && c.LocalMultiaddr().String() == g.listen && manifest.ValidateAddress(c.RemoteMultiaddr().String()) == nil
}
func (g *gater) InterceptSecured(dir network.Direction, id peer.ID, c network.ConnMultiaddrs) bool {
	if !g.InterceptPeerDial(id) || manifest.ValidateAddress(c.LocalMultiaddr().String()) != nil || manifest.ValidateAddress(c.RemoteMultiaddr().String()) != nil {
		return false
	}
	if dir == network.DirInbound {
		return c.LocalMultiaddr().String() == g.listen
	}
	return c.RemoteMultiaddr().String() == g.allowed[id]
}
func (g *gater) InterceptUpgraded(c network.Conn) (bool, control.DisconnectReason) {
	return g.InterceptSecured(c.Stat().Direction, c.RemotePeer(), c), 0
}
