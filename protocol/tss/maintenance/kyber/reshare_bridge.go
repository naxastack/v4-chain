package kyber

import (
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/session"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
)

const privateDealPhase uint16 = 21
const publicResponsePhase uint16 = 22

// Bridge applies the same authenticated, durable all-participant certificate
// protocol as DKG. Private encrypted deals never enter the broadcast journal.
type Bridge struct {
	m         manifest.Manifest
	local     uint16
	signer    wire.Signer
	next      func() uint32
	broadcast *session.Broadcast
	driver    *ReshareDriver
}

func NewBridge(m manifest.Manifest, old PublicContext, local uint16, auth []byte, cfg *frost.Config, signer wire.Signer, journal session.EchoRecorder, next func() uint32) (*Bridge, error) {
	if e := m.ValidateTransport(); e != nil {
		return nil, e
	}
	b, e := session.NewBroadcast(m, local, signer, journal, next)
	if e != nil {
		return nil, e
	}
	d, e := NewReshareDriver(m, old, local, auth, cfg)
	if e != nil {
		return nil, e
	}
	return &Bridge{m: m, local: local, signer: signer, next: next, broadcast: b, driver: d}, nil
}
func (b *Bridge) Driver() *ReshareDriver { return b.driver }
func (b *Bridge) Start() ([]wire.Frame, error) {
	packets, e := b.driver.Start()
	if e != nil {
		return nil, e
	}
	return b.wrap(packets)
}
func (b *Bridge) wrap(packets []Outbound) ([]wire.Frame, error) {
	var out []wire.Frame
	for _, p := range packets {
		phase := publicResponsePhase
		if p.Recipient != 0 {
			phase = privateDealPhase
		}
		f, e := wire.NewFrame(b.m, wire.Data, b.local, p.Recipient, phase, b.next(), p.Payload, b.signer)
		if e != nil {
			return nil, e
		}
		if p.Recipient == b.local {
			frames, e := b.Receive(f)
			if e != nil {
				return nil, e
			}
			out = append(out, frames...)
			continue
		}
		out = append(out, f)
		if p.Recipient == 0 {
			frames, e := b.Receive(f)
			if e != nil {
				return nil, e
			}
			out = append(out, frames...)
		}
	}
	return out, nil
}
func (b *Bridge) check(f wire.Frame) error {
	hash, e := b.m.Digest()
	if e != nil {
		return e
	}
	member, ok := b.m.Route(f.Header.SenderSlot)
	if !ok || f.Header.NetworkID != b.m.NetworkID || f.Header.SessionID != b.m.SessionID || f.Header.ManifestHash != hash {
		return tss.ErrAuth
	}
	if e = f.Verify(member.IdentityPublic); e != nil {
		return e
	}
	if f.Header.Phase != privateDealPhase && f.Header.Phase != publicResponsePhase {
		return tss.ErrProtocol
	}
	return nil
}
func (b *Bridge) preflightPublic(raw []byte, origin uint16) error {
	p, e := b.driver.decode(raw)
	if e != nil {
		return e
	}
	role, ok := b.driver.roles[origin]
	if !ok || !role.NewReceiver || p.Kind != 2 || p.Deal != nil || p.Response == nil || p.Response.Response == nil || p.Response.Index >= uint32(len(b.m.Old.Members)) || !b.driver.dealer(uint16(p.Response.Index+1)) || p.Response.Response.Index != uint32(role.NextSlot-1) || len(p.Response.Response.SessionID) != 32 || len(p.Response.Response.Signature) != 65 || !p.Response.Response.Status {
		return tss.ErrAuth
	}
	return nil
}
func (b *Bridge) Receive(f wire.Frame) ([]wire.Frame, error) {
	if e := b.check(f); e != nil {
		return nil, e
	}
	switch f.Header.Kind {
	case wire.Data:
		if f.Header.RecipientSlot != 0 {
			if f.Header.Phase != privateDealPhase || f.Header.RecipientSlot != b.local {
				return nil, tss.ErrAuth
			}
			packets, e := b.driver.Receive(f.Payload, f.Header.SenderSlot, b.local)
			if e != nil {
				return nil, e
			}
			return b.wrap(packets)
		}
		if f.Header.Phase != publicResponsePhase {
			return nil, tss.ErrProtocol
		}
		if e := b.preflightPublic(f.Payload, f.Header.SenderSlot); e != nil {
			return nil, e
		}
		echo, e := b.broadcast.OnStatement(f)
		if e != nil {
			return nil, e
		}
		frames, e := b.echo(echo)
		if e != nil {
			return nil, e
		}
		return append([]wire.Frame{echo}, frames...), nil
	case wire.Echo:
		return b.echo(f)
	case wire.Certificate:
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
	frames, e := b.certificate(*cert)
	if e != nil {
		return nil, e
	}
	return append([]wire.Frame{*cert}, frames...), nil
}
func (b *Bridge) certificate(f wire.Frame) ([]wire.Frame, error) {
	if f.Header.Phase != publicResponsePhase {
		return nil, tss.ErrProtocol
	}
	statement, fresh, e := b.broadcast.OnCertificate(f)
	if e != nil || !fresh {
		return nil, e
	}
	if statement.Header.Phase != publicResponsePhase {
		return nil, tss.ErrProtocol
	}
	if e = b.preflightPublic(statement.Payload, statement.Header.SenderSlot); e != nil {
		return nil, e
	}
	packets, e := b.driver.Receive(statement.Payload, statement.Header.SenderSlot, 0)
	if e != nil {
		return nil, e
	}
	return b.wrap(packets)
}
