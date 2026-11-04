package runner

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
)

func paymentSigners(c manifest.Committee, index int) []uint16 {
	n, t := len(c.Members), int(c.RequiredSigners)
	selected := map[uint16]bool{}
	// Where possible every payment exercises a genuinely new joining member.
	for _, v := range c.Members {
		if strings.HasPrefix(v.NodeID, "J") {
			selected[v.Slot] = true
			break
		}
	}
	for k := 0; len(selected) < t && k < n; k++ {
		selected[uint16((index+k)%n+1)] = true
	}
	slots := make([]uint16, 0, t)
	for slot := range selected {
		slots = append(slots, slot)
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i] < slots[j] })
	return slots
}

func SignPaymentWithWorkers(ctx context.Context, binary string, p *Plan, h maintenance.History, path []uint32, payment bitcoin.PaymentPlan, index int) (SigningSessionReport, error) {
	current, e := h.Current()
	if e != nil {
		return SigningSessionReport{}, e
	}
	next := *p
	m := p.Manifest
	next.Manifest = m
	m.Operation = manifest.Sign
	m.Old = current.Committee
	m.Next = current.Committee
	m.OldEpoch = current.Epoch
	m.NextEpoch = current.Epoch
	m.RootPoint = bytes.Clone(current.RootPoint[:])
	m.ChainCode = bytes.Clone(current.ChainCode[:])
	m.Path = append([]uint32(nil), path...)
	m.Signers = paymentSigners(current.Committee, index)
	m.Payment, e = bitcoin.EncodePaymentRequest(payment)
	if e != nil {
		return SigningSessionReport{}, e
	}
	digest, e := bitcoin.PaymentHash(payment)
	if e != nil {
		return SigningSessionReport{}, e
	}
	m.MessageDigest = bytes.Clone(digest[:])
	if _, e = rand.Read(m.SessionID[:]); e != nil {
		return SigningSessionReport{}, tss.ErrIO
	}
	m.Participants = nil
	for i, slot := range m.Signers {
		v := current.Committee.Members[slot-1]
		m.Participants = append(m.Participants, manifest.RoleMember{RouteSlot: uint16(i + 1), NodeID: v.NodeID, OldSlot: slot, OldDealer: true})
	}
	if e = m.ValidateTransport(); e != nil {
		return SigningSessionReport{}, e
	}
	raw, e := json.Marshal(m)
	if e != nil {
		return SigningSessionReport{}, e
	}
	next.Manifest = m
	next.ManifestFile = filepath.Join(next.Root, fmt.Sprintf("payment-%x.json", m.SessionID[:8]))
	if e = store.WritePublicExclusive(next.ManifestFile, raw); e != nil {
		return SigningSessionReport{}, e
	}
	return RunSigningPlan(ctx, binary, &next, h.Initial.Root)
}
