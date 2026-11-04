package taurus

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/math/polynomial"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"github.com/taurusgroup/multi-party-sig/pkg/taproot"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
	"github.com/taurusgroup/multi-party-sig/protocols/frost/keygen"
)

var ErrNotReady = errors.New("DKG result is not yet certified")

func stringPartyID(b [32]byte) party.ID { return party.ID(string(b[:])) }

type PublicPoint struct {
	Slot  uint16
	Point [33]byte
}
type PublicResult struct {
	RootPoint          [33]byte
	ChainCode          [32]byte
	VerificationShares []PublicPoint
	CommitmentDigest   [32]byte
}
type Outbound struct {
	Payload          []byte
	Recipient, Round uint16
}
type messageKey struct {
	from, round, to uint16
	broadcast       bool
}

// Driver is single-owner state. Receive only accepts public messages AFTER the
// caller verifies their all-member certificate; private input comes from the
// authenticated stream. No private payload is journaled or exported as a result.
type Driver struct {
	h              *protocol.MultiHandler
	c              *Codec
	closed         bool
	seen           map[messageKey][32]byte
	own            map[messageKey][32]byte
	commitments    map[uint16]*polynomial.Exponent
	rawCommitments map[uint16][]byte
	certified      map[messageKey]bool
	output         bitcoin.OutputPlan
	previous       *frost.Config
}

func NewSigningDriver(m manifest.Manifest, local uint16, cfg *frost.Config, rootID [32]byte) (*Driver, error) {
	h, c, out, e := NewSigningSession(m, local, cfg, rootID)
	if e != nil {
		return nil, e
	}
	return &Driver{h: h, c: c, seen: map[messageKey][32]byte{}, own: map[messageKey][32]byte{}, certified: map[messageKey]bool{}, output: out}, nil
}

func NewDriver(m manifest.Manifest, local uint16) (*Driver, error) {
	h, c, e := NewSession(m, local)
	if e != nil {
		return nil, e
	}
	return &Driver{h: h, c: c, seen: map[messageKey][32]byte{}, own: map[messageKey][32]byte{}, commitments: map[uint16]*polynomial.Exponent{}, rawCommitments: map[uint16][]byte{}, certified: map[messageKey]bool{}}, nil
}
func (d *Driver) Outgoing() <-chan *protocol.Message { return d.h.Listen() }
func (d *Driver) OutputClosed()                      { d.closed = true }
func (d *Driver) Stop()                              { d.h.Stop() }
func (d *Driver) WrapOutgoing(msg *protocol.Message) (Outbound, error) {
	var p Outbound
	raw, e := d.c.Encode(msg)
	if e != nil {
		return p, e
	}
	p = Outbound{Payload: raw, Round: uint16(msg.RoundNumber)}
	if msg.To != "" {
		for _, m := range d.c.m.Next.Members {
			id, _ := manifest.SDKPartyID(m.Slot)
			if bytes.Equal([]byte(msg.To), id[:]) {
				p.Recipient, _ = d.c.m.Slot(m.NodeID)
				break
			}
		}
		if p.Recipient == 0 {
			return Outbound{}, tss.ErrAuth
		}
	}
	if p.Recipient == 0 {
		key := messageKey{d.c.local, p.Round, 0, true}
		hash := sha256.Sum256(raw)
		if old, ok := d.own[key]; ok && old != hash {
			return Outbound{}, tss.ErrConflict
		}
		d.own[key] = hash
	}
	return p, nil
}
func (d *Driver) Receive(raw []byte, origin, recipient uint16) error {
	msg, e := d.c.Decode(raw, origin, recipient)
	if e != nil {
		return e
	}
	key := messageKey{origin, uint16(msg.RoundNumber), recipient, msg.Broadcast}
	hash := sha256.Sum256(raw)
	if old, ok := d.seen[key]; ok {
		if old != hash {
			return tss.ErrConflict
		}
		return nil
	}
	if len(d.seen) >= 3*len(d.c.m.Next.Members) {
		return tss.ErrResource
	}
	if origin == d.c.local {
		if recipient != 0 || d.own[key] != hash {
			return tss.ErrConflict
		}
	}
	if msg.Broadcast {
		d.certified[key] = true
		if msg.RoundNumber == 2 && (d.c.m.Operation == manifest.DKG || d.c.m.Operation == manifest.Refresh) {
			validate := keygen.ValidateDKGData
			if d.c.m.Operation == manifest.Refresh {
				validate = keygen.ValidateRefreshData
			}
			phi, e := validate(2, true, msg.Data, int(d.c.m.Next.RequiredSigners)-1)
			if e != nil {
				return tss.ErrProtocol
			}
			d.commitments[origin] = phi
			d.rawCommitments[origin] = bytes.Clone(msg.Data)
		}
	}
	d.seen[key] = hash
	if origin != d.c.local {
		d.h.Accept(msg)
	}
	return nil
}
func (d *Driver) Result() (*frost.Config, PublicResult, error) {
	var p PublicResult
	if d.c.m.Operation != manifest.DKG {
		return nil, p, tss.ErrOperationNotImplemented
	}
	n := len(d.c.m.Next.Members)
	if !d.closed || len(d.certified) != 2*n || len(d.commitments) != n {
		return nil, p, ErrNotReady
	}
	r, e := d.h.Result()
	if e != nil {
		return nil, p, tss.ErrProtocol
	}
	cfg, ok := r.(*frost.Config)
	if !ok || cfg == nil || cfg.PrivateShare == nil || cfg.PublicKey == nil || cfg.VerificationShares == nil || cfg.Threshold != int(d.c.m.Next.RequiredSigners)-1 || len(cfg.ChainKey) != 32 || len(cfg.VerificationShares.Points) != n {
		return nil, p, tss.ErrProtocol
	}
	local, _ := d.c.m.Route(d.c.local)
	id, _ := manifest.SDKPartyID(local.Slot)
	if !bytes.Equal([]byte(cfg.ID), id[:]) {
		return nil, p, tss.ErrAuth
	}
	exps := make([]*polynomial.Exponent, 0, n)
	var transcript bytes.Buffer
	transcript.WriteString("naxa/tss/dkg/commitments/v1")
	_ = binary.Write(&transcript, binary.BigEndian, uint16(n))
	for slot := uint16(1); int(slot) <= n; slot++ {
		exps = append(exps, d.commitments[slot])
		_ = binary.Write(&transcript, binary.BigEndian, slot)
		raw := d.rawCommitments[slot]
		_ = binary.Write(&transcript, binary.BigEndian, uint32(len(raw)))
		transcript.Write(raw)
	}
	sum, e := polynomial.Sum(exps)
	if e != nil || sum.Degree() != cfg.Threshold {
		return nil, p, tss.ErrProtocol
	}
	highest, e := sum.PublicCoefficient(cfg.Threshold)
	if e != nil || highest.IsIdentity() || !sum.Constant().Equal(cfg.PublicKey) || cfg.PublicKey.IsIdentity() {
		return nil, p, tss.ErrProtocol
	}
	ownPoint := cfg.VerificationShares.Points[cfg.ID]
	if ownPoint == nil || !cfg.PrivateShare.ActOnBase().Equal(ownPoint) {
		return nil, p, tss.ErrProtocol
	}
	for slot := uint16(1); int(slot) <= n; slot++ {
		id, _ := manifest.SDKPartyID(slot)
		point := cfg.VerificationShares.Points[stringPartyID(id)]
		if point == nil || !sum.Evaluate(stringPartyID(id).Scalar(curve.Secp256k1{})).Equal(point) {
			return nil, p, tss.ErrProtocol
		}
		raw, e := point.MarshalBinary()
		if e != nil || len(raw) != 33 {
			return nil, p, tss.ErrProtocol
		}
		v := PublicPoint{Slot: slot}
		copy(v.Point[:], raw)
		p.VerificationShares = append(p.VerificationShares, v)
	}
	raw, e := cfg.PublicKey.MarshalBinary()
	if e != nil || len(raw) != 33 {
		return nil, p, tss.ErrProtocol
	}
	copy(p.RootPoint[:], raw)
	copy(p.ChainCode[:], cfg.ChainKey)
	p.CommitmentDigest = sha256.Sum256(transcript.Bytes())
	return cfg, p, nil
}

// SigningResult verifies the final BIP340 result only after every bound
// participant's two public rounds passed the original certificate gate.
// Its owner must durably finish the one-use signing reservation before publish.
func (d *Driver) SigningResult() ([]byte, bitcoin.OutputPlan, error) {
	if d.c.m.Operation != manifest.Sign {
		return nil, bitcoin.OutputPlan{}, tss.ErrOperationNotImplemented
	}
	if !d.closed || len(d.certified) != 2*len(d.c.m.Participants) {
		return nil, bitcoin.OutputPlan{}, ErrNotReady
	}
	r, e := d.h.Result()
	if e != nil {
		return nil, bitcoin.OutputPlan{}, tss.ErrProtocol
	}
	sig, ok := r.(taproot.Signature)
	if !ok || len(sig) != 64 || !taproot.PublicKey(d.output.Key[:]).Verify(sig, d.c.m.MessageDigest) {
		return nil, bitcoin.OutputPlan{}, tss.ErrProtocol
	}
	out := d.output
	out.Script = bytes.Clone(out.Script)
	return bytes.Clone(sig), out, nil
}
