package taurus

import (
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/session"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
)

// Bridge gates SDK public input on original, all-member signed certificates.
// Its owner must send every returned frame through the bounded transport. A
// transport failure aborts the session; no private payload reaches Broadcast.
// Methods are single-owner, just like Driver and session.Broadcast.
type Bridge struct {
	m         manifest.Manifest
	local     uint16
	signer    wire.Signer
	next      func() uint32
	broadcast *session.Broadcast
	driver    *Driver
}

func NewBridge(m manifest.Manifest, local uint16, signer wire.Signer, journal session.EchoRecorder, next func() uint32) (*Bridge, error) {
	b, e := session.NewBroadcast(m, local, signer, journal, next)
	if e != nil {
		return nil, e
	}
	d, e := NewDriver(m, local)
	if e != nil {
		return nil, e
	}
	return &Bridge{m: m, local: local, signer: signer, next: next, broadcast: b, driver: d}, nil
}
func (b *Bridge) Driver() *Driver { return b.driver }

func NewSigningBridge(m manifest.Manifest, local uint16, signer wire.Signer, journal session.EchoRecorder, next func() uint32, cfg *frost.Config, rootID [32]byte) (*Bridge, error) {
	b, e := session.NewBroadcast(m, local, signer, journal, next)
	if e != nil {
		return nil, e
	}
	d, e := NewSigningDriver(m, local, cfg, rootID)
	if e != nil {
		return nil, e
	}
	return &Bridge{m: m, local: local, signer: signer, next: next, broadcast: b, driver: d}, nil
}

// Outgoing wraps native output and handles the local signed echo immediately.
// The returned private frame has exactly one nonzero recipient.
func (b *Bridge) Outgoing(msg *protocol.Message) ([]wire.Frame, error) {
	p, e := b.driver.WrapOutgoing(msg)
	if e != nil {
		return nil, e
	}
	f, e := wire.NewFrame(b.m, wire.Data, b.local, p.Recipient, 10+p.Round, b.next(), p.Payload, b.signer)
	if e != nil {
		return nil, e
	}
	if p.Recipient != 0 {
		return []wire.Frame{f}, nil
	}
	out, e := b.Receive(f)
	if e != nil {
		return nil, e
	}
	return append([]wire.Frame{f}, out...), nil
}

func (b *Bridge) Receive(f wire.Frame) ([]wire.Frame, error) {
	hash, e := b.m.Digest()
	if e != nil {
		return nil, e
	}
	member, ok := b.m.Route(f.Header.SenderSlot)
	if !ok || f.Header.NetworkID != b.m.NetworkID || f.Header.SessionID != b.m.SessionID || f.Header.ManifestHash != hash {
		return nil, tss.ErrAuth
	}
	if e = f.Verify(member.IdentityPublic); e != nil {
		return nil, e
	}
	if f.Header.Phase != 12 && f.Header.Phase != 13 {
		return nil, tss.ErrProtocol
	}
	switch f.Header.Kind {
	case wire.Data:
		if f.Header.RecipientSlot != 0 {
			if f.Header.RecipientSlot != b.local || f.Header.Phase != 13 {
				return nil, tss.ErrAuth
			}
			return nil, b.driver.Receive(f.Payload, f.Header.SenderSlot, b.local)
		}
		// Validate native framing before spending a durable echo or certifying it.
		msg, e := b.driver.c.Decode(f.Payload, f.Header.SenderSlot, 0)
		if e != nil {
			return nil, e
		}
		if uint16(msg.RoundNumber)+10 != f.Header.Phase {
			return nil, tss.ErrProtocol
		}
		echo, e := b.broadcast.OnStatement(f)
		if e != nil {
			return nil, e
		}
		out, e := b.echo(echo)
		if e != nil {
			return nil, e
		}
		return append([]wire.Frame{echo}, out...), nil
	case wire.Echo:
		return b.echo(f)
	case wire.Certificate:
		if len(f.Payload) > 32768 {
			return nil, tss.ErrResource
		}
		return b.certificate(f)
	default:
		return nil, tss.ErrProtocol
	}
}
func (b *Bridge) echo(f wire.Frame) ([]wire.Frame, error) {
	cert, e := b.broadcast.OnEcho(f)
	if e != nil || cert == nil {
		return nil, e
	}
	if _, e = b.certificate(*cert); e != nil {
		return nil, e
	}
	return []wire.Frame{*cert}, nil
}
func (b *Bridge) certificate(f wire.Frame) ([]wire.Frame, error) {
	statement, fresh, e := b.broadcast.OnCertificate(f)
	if e != nil || !fresh {
		return nil, e
	}
	msg, e := b.driver.c.Decode(statement.Payload, statement.Header.SenderSlot, 0)
	if e != nil {
		return nil, e
	}
	if uint16(msg.RoundNumber)+10 != statement.Header.Phase {
		return nil, tss.ErrProtocol
	}
	return nil, b.driver.Receive(statement.Payload, statement.Header.SenderSlot, 0)
}
