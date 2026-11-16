package taurus

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/fxamacker/cbor/v2"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
	"io"
)

var signMode = func() cbor.DecMode {
	m, e := (cbor.DecOptions{DupMapKey: cbor.DupMapKeyEnforcedAPF, MaxNestedLevels: 4, MaxArrayElements: 16, MaxMapPairs: 16, IndefLength: cbor.IndefLengthForbidden, TagsMd: cbor.TagsForbidden, ExtraReturnErrors: cbor.ExtraDecErrorUnknownField}).DecMode()
	if e != nil {
		panic(e)
	}
	return m
}()

func signDecode(raw []byte, out interface{}) error {
	if len(raw) == 0 || len(raw) > 512 {
		return tss.ErrProtocol
	}
	d := signMode.NewDecoder(bytes.NewReader(raw))
	if d.Decode(out) != nil {
		return tss.ErrProtocol
	}
	var extra interface{}
	if d.Decode(&extra) != io.EOF {
		return tss.ErrProtocol
	}
	return nil
}
func validateSignData(round uint16, raw []byte) error {
	var m map[string]cbor.RawMessage
	if signDecode(raw, &m) != nil {
		return tss.ErrProtocol
	}
	keys := []string{"D_i", "E_i"}
	size := 33
	if round == 3 {
		keys = []string{"Z_i"}
		size = 32
	} else if round != 2 {
		return tss.ErrProtocol
	}
	if len(m) != len(keys) {
		return tss.ErrProtocol
	}
	g := curve.Secp256k1{}
	for _, key := range keys {
		v := m[key]
		if len(v) == 0 || v[0]>>5 != 2 {
			return tss.ErrProtocol
		}
		var b []byte
		if signDecode(v, &b) != nil || len(b) != size {
			return tss.ErrProtocol
		}
		if size == 33 {
			p := g.NewPoint()
			if (b[0] != 2 && b[0] != 3) || p.UnmarshalBinary(b) != nil || p.IsIdentity() {
				return tss.ErrProtocol
			}
		} else if g.NewScalar().UnmarshalBinary(b) != nil {
			return tss.ErrProtocol
		}
	}
	return nil
}

func NewSigningSession(m manifest.Manifest, local uint16, cfg *frost.Config, rootID [32]byte) (*protocol.MultiHandler, *Codec, bitcoin.OutputPlan, error) {
	var out bitcoin.OutputPlan
	if rootID == ([32]byte{}) {
		return nil, nil, out, tss.ErrConfig
	}
	if m.Operation != manifest.Sign {
		return nil, nil, out, tss.ErrOperationNotImplemented
	}
	if e := m.ValidateTransport(); e != nil {
		return nil, nil, out, e
	}
	// Decode freezes all caller-owned slices before creating any signing nonce.
	raw, e := json.Marshal(m)
	if e != nil {
		return nil, nil, out, e
	}
	m, e = manifest.Decode(raw)
	if e != nil {
		return nil, nil, out, e
	}
	member, ok := m.Route(local)
	if !ok {
		return nil, nil, out, tss.ErrAuth
	}
	own, e := manifest.SDKPartyID(member.Slot)
	if e != nil || cfg == nil || cfg.VerificationShares == nil || cfg.ID != party.ID(string(own[:])) || cfg.Threshold != int(m.Old.RequiredSigners)-1 || len(cfg.VerificationShares.Points) != len(m.Old.Members) {
		return nil, nil, out, tss.ErrAuth
	}
	root := bitcoin.PublicRoot{}
	copy(root.Point[:], m.RootPoint)
	copy(root.ChainCode[:], m.ChainCode)
	plan, e := bitcoin.DerivePath(root, m.Path)
	if e != nil {
		return nil, nil, out, e
	}
	out, e = bitcoin.BuildOutput(plan)
	if e != nil {
		return nil, nil, out, e
	}
	paymentHash, e := bitcoin.ValidateSigningPayment(m.Payment, out)
	if e != nil || !bytes.Equal(paymentHash[:], m.MessageDigest) {
		return nil, nil, out, tss.ErrConfig
	}
	if e = bitcoin.ValidatePaymentBinding(m.Payment, out, m.SessionID, rootID, m.OldEpoch, m.Old.RequiredSigners, m.Signers, m.Path); e != nil {
		return nil, nil, out, e
	}
	localConfig, e := bitcoin.PrepareLocalSigner(cfg, plan, out)
	if e != nil {
		return nil, nil, out, e
	}
	ids := make([]party.ID, 0, len(m.Signers))
	for _, slot := range m.Signers {
		id, _ := manifest.SDKPartyID(slot)
		ids = append(ids, party.ID(string(id[:])))
	}
	digest, e := m.Digest()
	if e != nil {
		return nil, nil, out, e
	}
	input := append([]byte("naxa/tss/sign/start/v1"), digest[:]...)
	input = append(input, rootID[:]...)
	binding := sha256.Sum256(input)
	h, desc, e := frost.NewSigningSession(localConfig, ids, paymentHash[:], binding[:])
	if e != nil {
		return nil, nil, out, tss.ErrProtocol
	}
	return h, &Codec{m: m, local: local, desc: desc}, out, nil
}
