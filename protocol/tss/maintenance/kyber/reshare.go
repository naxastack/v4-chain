package kyber

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"sort"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	adapter "github.com/dydxprotocol/v4-chain/protocol/tss/sdk/taurus"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
	api "go.dedis.ch/kyber/v3"
	"go.dedis.ch/kyber/v3/share"
	native "go.dedis.ch/kyber/v3/share/dkg/pedersen"
	vss "go.dedis.ch/kyber/v3/share/vss/pedersen"
)

var ErrNotReady = errors.New("resharing is not certified")

const MaxPacketBytes = 16384

// Outbound is opaque protocol data, never a public-log or journal payload.
type Outbound struct {
	Recipient uint16
	Payload   []byte
}

func (Outbound) String() string { return "ReshareOutbound[REDACTED]" }

type packet struct {
	Binding  [32]byte
	Kind     uint8
	Deal     *native.Deal
	Response *native.Response
}
type packetKey struct {
	kind                     uint8
	origin, dealer, receiver uint16
}

// ReshareDriver is single-owner. Public packets must be certified by the
// transport's all-participant broadcast before Receive; private deals are
// delivered only to their authenticated recipient. Complaints fail closed:
// this validation adapter never publishes plaintext justification shares.
type ReshareDriver struct {
	m                        manifest.Manifest
	old                      PublicContext
	local                    manifest.RoleMember
	binding                  [32]byte
	h                        *native.DistKeyGenerator
	roles                    map[uint16]manifest.RoleMember
	seen                     map[packetKey][32]byte
	deals                    map[uint16]bool
	responses                map[[2]uint16]bool
	certified                map[[2]uint16]bool
	pending                  map[[2]uint16]*native.Response
	started, stopped, failed bool
}

func (*ReshareDriver) String() string { return "ReshareDriver[REDACTED]" }

func NewReshareDriver(m manifest.Manifest, old PublicContext, local uint16, auth []byte, cfg *frost.Config) (*ReshareDriver, error) {
	if m.Operation != manifest.Reshare || m.Validate() != nil || len(m.Old.Members) > 4 || len(m.Next.Members) > 4 || len(m.Participants) > 8 || m.OldEpoch != old.Epoch || m.NextEpoch != old.Epoch+1 || m.NetworkID != old.NetworkID || old.RootID == ([32]byte{}) || m.Old.RequiredSigners != old.Required || len(m.Old.Members) != len(old.Shares) || !bytes.Equal(m.RootPoint, old.RootPoint[:]) || !bytes.Equal(m.ChainCode, old.ChainCode[:]) {
		return nil, tss.ErrConfig
	}
	a, _ := json.Marshal(m.Old)
	b, _ := json.Marshal(old.Committee)
	if !bytes.Equal(a, b) {
		return nil, tss.ErrAuth
	}
	// Freeze the public input so a caller cannot mutate identities mid-session.
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, tss.ErrConfig
	}
	m, err = manifest.Decode(raw)
	if err != nil {
		return nil, err
	}
	coeffs, err := old.Coefficients()
	if err != nil {
		return nil, err
	}
	manifestHash, err := m.Digest()
	if err != nil {
		return nil, err
	}
	bound := append([]byte("naxa/tss/reshare/local-root/v1"), manifestHash[:]...)
	bound = append(bound, old.RootID[:]...)
	binding := sha256.Sum256(bound)
	old.Shares = append([]adapter.PublicPoint(nil), old.Shares...)
	old.Committee = m.Old
	d := &ReshareDriver{m: m, old: old, binding: binding, roles: map[uint16]manifest.RoleMember{}, seen: map[packetKey][32]byte{}, deals: map[uint16]bool{}, responses: map[[2]uint16]bool{}, certified: map[[2]uint16]bool{}, pending: map[[2]uint16]*native.Response{}}
	for _, r := range m.Participants {
		d.roles[r.RouteSlot] = r
		if r.RouteSlot == local {
			d.local = r
		}
	}
	if d.local.RouteSlot == 0 || len(auth) != 32 {
		return nil, tss.ErrAuth
	}
	s := NewSuite()
	secret := s.Scalar()
	if secret.UnmarshalBinary(auth) != nil || secret.Equal(s.Scalar().Zero()) {
		return nil, tss.ErrAuth
	}
	publics := func(c manifest.Committee) ([]api.Point, error) {
		out := make([]api.Point, len(c.Members))
		for i, v := range c.Members {
			if len(v.DKGAuthPublic) != 33 {
				return nil, tss.ErrConfig
			}
			var raw [33]byte
			copy(raw[:], v.DKGAuthPublic)
			p, err := DecodePoint(raw, false)
			if err != nil {
				return nil, err
			}
			out[i] = p
			if v.NodeID == d.local.NodeID && !s.Point().Mul(secret, nil).Equal(p) {
				return nil, tss.ErrAuth
			}
		}
		return out, nil
	}
	oldP, err := publics(m.Old)
	if err != nil {
		return nil, err
	}
	newP, err := publics(m.Next)
	if err != nil {
		return nil, err
	}
	var own *share.PriShare
	if d.local.OldDealer {
		own, err = ImportLocal(old, d.local.OldSlot, cfg)
		if err != nil {
			return nil, err
		}
	} else if cfg != nil {
		return nil, tss.ErrAuth
	}
	var previous *native.DistKeyShare
	if own != nil {
		previous = &native.DistKeyShare{Commits: coeffs, Share: own}
	}
	d.h, err = native.NewDistKeyHandler(&native.Config{Suite: s, Longterm: secret, OldNodes: oldP, NewNodes: newP, Share: previous, PublicCoeffs: coeffs, Threshold: int(m.Next.RequiredSigners), OldThreshold: int(m.Old.RequiredSigners)})
	if err != nil {
		return nil, tss.ErrProtocol
	}
	return d, nil
}
func (d *ReshareDriver) encode(p packet) ([]byte, error) {
	p.Binding = d.binding
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, tss.ErrProtocol
	}
	if len(raw) > MaxPacketBytes {
		return nil, tss.ErrResource
	}
	return raw, nil
}
func (d *ReshareDriver) decode(raw []byte) (packet, error) {
	var p packet
	if len(raw) == 0 || len(raw) > MaxPacketBytes {
		return p, tss.ErrResource
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&p) != nil {
		return p, tss.ErrProtocol
	}
	var extra interface{}
	if dec.Decode(&extra) != io.EOF {
		return p, tss.ErrProtocol
	}
	canonical, err := json.Marshal(p)
	if err != nil || !bytes.Equal(canonical, raw) || p.Binding != d.binding {
		return p, tss.ErrProtocol
	}
	return p, nil
}
func (d *ReshareDriver) receiver(slot uint16) (manifest.RoleMember, bool) {
	for _, r := range d.roles {
		if r.NewReceiver && r.NextSlot == slot {
			return r, true
		}
	}
	return manifest.RoleMember{}, false
}
func (d *ReshareDriver) dealer(slot uint16) bool {
	for _, r := range d.roles {
		if r.OldDealer && r.OldSlot == slot {
			return true
		}
	}
	return false
}
func (d *ReshareDriver) Start() (out []Outbound, retErr error) {
	defer func() {
		if retErr != nil {
			d.failed = true
		}
	}()
	if d.started || d.stopped {
		return nil, tss.ErrReplay
	}
	d.started = true
	if !d.local.OldDealer {
		return nil, nil
	}
	deals, err := d.h.Deals()
	if err != nil {
		return nil, tss.ErrProtocol
	}
	var indexes []int
	for i := range deals {
		indexes = append(indexes, i)
	}
	sort.Ints(indexes)
	for _, i := range indexes {
		role, ok := d.receiver(uint16(i + 1))
		if !ok {
			return nil, tss.ErrAuth
		}
		raw, err := d.encode(packet{Kind: 1, Deal: deals[i]})
		if err != nil {
			return nil, err
		}
		out = append(out, Outbound{Recipient: role.RouteSlot, Payload: raw})
	}
	return out, nil
}
func (d *ReshareDriver) Receive(raw []byte, origin, recipient uint16) (out []Outbound, retErr error) {
	defer func() {
		if retErr != nil {
			d.failed = true
		}
	}()
	if !d.started || d.stopped || d.failed {
		return nil, tss.ErrProtocol
	}
	r, ok := d.roles[origin]
	if !ok {
		return nil, tss.ErrAuth
	}
	p, err := d.decode(raw)
	if err != nil {
		return nil, err
	}
	var key packetKey
	if p.Kind == 1 && p.Deal != nil && p.Response == nil {
		v := p.Deal
		if !r.OldDealer || !d.local.NewReceiver || recipient != d.local.RouteSlot || v.Index != uint32(r.OldSlot-1) || v.Deal == nil || len(v.Signature) != 65 || len(v.Deal.DHKey) != 33 || len(v.Deal.Signature) != 65 || len(v.Deal.Nonce) != 12 || len(v.Deal.Cipher) < 16 || len(v.Deal.Cipher) > 8192 {
			return nil, tss.ErrAuth
		}
		key = packetKey{1, origin, r.OldSlot, d.local.NextSlot}
	} else if p.Kind == 2 && p.Response != nil && p.Deal == nil {
		v := p.Response
		if !r.NewReceiver || recipient != 0 || v.Response == nil || v.Index >= uint32(len(d.m.Old.Members)) || !d.dealer(uint16(v.Index+1)) || v.Response.Index != uint32(r.NextSlot-1) || len(v.Response.SessionID) != 32 || len(v.Response.Signature) != 65 || v.Response.Status != vss.StatusApproval {
			return nil, tss.ErrAuth
		}
		key = packetKey{2, origin, uint16(v.Index + 1), r.NextSlot}
	} else {
		return nil, tss.ErrProtocol
	}
	digest := sha256.Sum256(raw)
	// Public Receive is called only after the original all-participant
	// certificate. Locally generated approvals do not skip this gate.
	if p.Kind == 2 {
		d.certified[[2]uint16{uint16(p.Response.Index + 1), r.NextSlot}] = true
	}
	if old, ok := d.seen[key]; ok {
		if old != digest {
			return nil, tss.ErrConflict
		}
		return nil, nil
	}
	if len(d.seen) >= 64 {
		return nil, tss.ErrResource
	}
	d.seen[key] = digest
	if p.Kind == 1 {
		response, err := d.h.ProcessDeal(p.Deal)
		if err != nil || response == nil || response.Response.Status != vss.StatusApproval {
			return nil, tss.ErrProtocol
		}
		dealer := uint16(p.Deal.Index + 1)
		d.deals[dealer] = true
		ownKey := [2]uint16{dealer, d.local.NextSlot}
		d.responses[ownKey] = true
		payload, err := d.encode(packet{Kind: 2, Response: response})
		if err != nil {
			return nil, err
		}
		own := packetKey{2, d.local.RouteSlot, dealer, d.local.NextSlot}
		d.seen[own] = sha256.Sum256(payload)
		for k, v := range d.pending {
			if k[0] == dealer {
				if err := d.response(v); err != nil {
					return nil, err
				}
				delete(d.pending, k)
			}
		}
		return []Outbound{{Payload: payload}}, nil
	}
	k := [2]uint16{uint16(p.Response.Index + 1), uint16(p.Response.Response.Index + 1)}
	if d.local.NewReceiver && !d.deals[k[0]] {
		if len(d.pending) >= 16 {
			return nil, tss.ErrResource
		}
		d.pending[k] = p.Response
		return nil, nil
	}
	return nil, d.response(p.Response)
}
func (d *ReshareDriver) response(r *native.Response) error {
	if _, err := d.h.ProcessResponse(r); err != nil {
		return tss.ErrProtocol
	}
	d.responses[[2]uint16{uint16(r.Index + 1), uint16(r.Response.Index + 1)}] = true
	return nil
}
func (d *ReshareDriver) Result() (*frost.Config, PublicContext, error) {
	var empty PublicContext
	if d.failed {
		return nil, empty, tss.ErrProtocol
	}
	if !d.started || d.stopped || len(d.pending) != 0 {
		return nil, empty, ErrNotReady
	}
	dealers := 0
	for _, r := range d.roles {
		if r.OldDealer {
			dealers++
		}
	}
	if len(d.responses) != dealers*len(d.m.Next.Members) || len(d.certified) != dealers*len(d.m.Next.Members) {
		return nil, empty, ErrNotReady
	}
	// The immutable manifest fixes the complete eligible dealer cohort. Every
	// receiver's approval for every eligible dealer has been certified; excluded
	// old members cannot change QUAL by arriving later. This is not an adaptive
	// first-t timeout choice or a weakened broadcast threshold.
	d.h.SetTimeout()
	qual := d.h.QUAL()
	if len(qual) != dealers || !d.h.ThresholdCertified() {
		return nil, empty, tss.ErrProtocol
	}
	for _, i := range qual {
		if !d.dealer(uint16(i + 1)) {
			return nil, empty, tss.ErrAuth
		}
	}
	if !d.local.NewReceiver {
		return nil, empty, nil
	}
	result, err := d.h.DistKeyShare()
	if err != nil {
		return nil, empty, tss.ErrProtocol
	}
	cfg, next, err := ExportLocal(d.old, result, uint16(len(d.m.Next.Members)), d.m.Next.RequiredSigners, d.local.NextSlot)
	next.Committee = d.m.Next
	return cfg, next, err
}
func (d *ReshareDriver) Stop() { d.stopped = true; d.h = nil; d.pending = nil }
