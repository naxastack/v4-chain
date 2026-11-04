package runner

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	worker "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"github.com/taurusgroup/multi-party-sig/pkg/taproot"
	"io"
	"os"
	"path/filepath"
	"time"
)

type SigningReport struct {
	Status, StateRoot string
	Source            BuildSource
	DKG               DKGReport
	Sessions          []SigningSessionReport
}
type SigningSessionReport struct {
	Manifest manifest.Manifest
	Workers  []worker.SigningSummary
}

func StartSigningWorker(ctx context.Context, binary string, p *Plan, node string, root [32]byte) (*Process, error) {
	if _, ok := p.Manifest.Slot(node); !ok {
		return nil, tss.ErrConfig
	}
	ready := filepath.Join(p.Root, fmt.Sprintf("sign-ready-%s-%x.json", node, p.Manifest.SessionID[:8]))
	c, e := start(ctx, binary, "worker", "--home", p.Homes[node], "--manifest", p.ManifestFile, "--node-id", node, "--root-id", fmt.Sprintf("%x", root), "--ready-out", ready)
	if e != nil {
		return nil, e
	}
	c.node = node
	c.readyFile = ready
	return c, nil
}

func checkSigningSummary(p *Plan, c *Process, s worker.SigningSummary, root dkg.PublicRoot, status string) error {
	hash, e := p.Manifest.Digest()
	if e != nil {
		return e
	}
	slot, ok := p.Manifest.Slot(c.node)
	if !ok {
		return tss.ErrAuth
	}
	member, _ := p.Manifest.Route(slot)
	r := s.Resources
	if s.RootID != root.RootID || s.Epoch != p.Manifest.OldEpoch || r.NodeID != c.node || r.PID != c.PID() || r.PeerID != member.PeerID || r.Status != status || r.SessionID != fmt.Sprintf("%x", p.Manifest.SessionID) || r.ManifestHash != fmt.Sprintf("%x", hash) {
		return tss.ErrAuth
	}
	plan, e := bitcoin.DerivePath(bitcoin.PublicRoot{Point: root.RootPoint, ChainCode: root.ChainCode}, p.Manifest.Path)
	if e != nil {
		return e
	}
	out, e := bitcoin.BuildOutput(plan)
	if e != nil {
		return e
	}
	a, _ := json.Marshal(out)
	b, _ := json.Marshal(s.Output)
	if !bytes.Equal(a, b) || len(s.Signature) != 64 || !taproot.PublicKey(out.Key[:]).Verify(s.Signature, p.Manifest.MessageDigest) {
		return tss.ErrProtocol
	}
	if e = bitcoin.VerifySignedPayment(p.Manifest.Payment, out, s.Signature); e != nil {
		return tss.ErrProtocol
	}
	if r.GoroutinesReady > 256 || r.ConnectionsReady > 20 || r.StreamsReady > 40 || s.MaxSDKStepMillis > 2000 {
		return tss.ErrResource
	}
	if status == "completed" && (r.AfterFD > r.BeforeFD || r.GoroutinesAfter > r.GoroutinesBefore || r.OwnedTasksAfter != 0 || r.PeakRSSBytes > 256<<20 || r.Journal.DBBytes > 32<<20 || r.CloseMillis > 5000) {
		return tss.ErrResource
	}
	return nil
}

func RunSigningPlan(ctx context.Context, binary string, p *Plan, root dkg.PublicRoot) (report SigningSessionReport, retErr error) {
	var children []*Process
	defer func() {
		retErr = errors.Join(retErr, stopAll(children))
		if retErr != nil {
			report = SigningSessionReport{}
		}
	}()
	for _, role := range p.Manifest.SortedParticipants() {
		c, e := StartSigningWorker(ctx, binary, p, role.NodeID, root.RootID)
		if e != nil {
			return report, e
		}
		children = append(children, c)
	}
	seen := map[int]bool{}
	var signature []byte
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for len(seen) < len(children) {
		for _, c := range children {
			select {
			case <-c.Done():
				result, _ := c.Wait(ctx)
				return report, fmt.Errorf("%w: signing worker %s exited before barrier exit=%d reason=%s", tss.ErrProtocol, c.node, result.ExitCode, result.Stderr)
			default:
			}
			if seen[c.PID()] {
				continue
			}
			raw, e := store.ReadPublic(c.readyFile, 65536)
			if errors.Is(e, os.ErrNotExist) {
				continue
			}
			if e != nil {
				return report, e
			}
			var s worker.SigningSummary
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if dec.Decode(&s) != nil {
				return report, tss.ErrProtocol
			}
			var extra any
			if dec.Decode(&extra) != io.EOF {
				return report, tss.ErrProtocol
			}
			if e = checkSigningSummary(p, c, s, root, "ready"); e != nil {
				return report, e
			}
			if signature != nil && !bytes.Equal(signature, s.Signature) {
				return report, tss.ErrConflict
			}
			signature = bytes.Clone(s.Signature)
			seen[c.PID()] = true
		}
		if len(seen) == len(children) {
			break
		}
		select {
		case <-ctx.Done():
			return report, ctx.Err()
		case <-tick.C:
		}
	}
	for _, c := range children {
		if e := c.Signal(); e != nil {
			return report, tss.ErrIO
		}
	}
	report.Manifest = p.Manifest
	for _, c := range children {
		result, e := c.Wait(ctx)
		if e != nil {
			return report, e
		}
		if result.ExitCode != 0 {
			return report, fmt.Errorf("%w: signing worker %s exit=%d reason=%s", tss.ErrProtocol, c.node, result.ExitCode, result.Stderr)
		}
		var s worker.SigningSummary
		dec := json.NewDecoder(bytesReader(result.Stdout))
		dec.DisallowUnknownFields()
		if dec.Decode(&s) != nil {
			return report, tss.ErrProtocol
		}
		var extra any
		if dec.Decode(&extra) != io.EOF {
			return report, tss.ErrProtocol
		}
		if e = checkSigningSummary(p, c, s, root, "completed"); e != nil {
			return report, e
		}
		if !bytes.Equal(signature, s.Signature) {
			return report, tss.ErrConflict
		}
		report.Workers = append(report.Workers, s)
	}
	if e := ctx.Err(); e != nil {
		return report, e
	}
	return report, nil
}

func RunSigningValidation(ctx context.Context, binary, parent string, n, required int) (report SigningReport, retErr error) {
	p, e := NewDKGPlan(ctx, binary, parent, n, required)
	if e != nil {
		return report, e
	}
	initial, e := RunDKGPlan(ctx, binary, p)
	if e != nil {
		return report, e
	}
	if len(initial.Workers) != n {
		return report, tss.ErrProtocol
	}
	root := initial.Workers[0].Root
	report = SigningReport{Status: "completed", StateRoot: p.Plan.Root, DKG: initial}
	report.Source, e = source(binary)
	if e != nil {
		return SigningReport{}, e
	}
	for index := uint32(0); index < 10; index++ {
		for mask := 1; mask < 1<<n; mask++ {
			var slots []uint16
			for i := 0; i < n; i++ {
				if mask&(1<<i) != 0 {
					slots = append(slots, uint16(i+1))
				}
			}
			if len(slots) != required {
				continue
			}
			next := *p.Plan
			next.Manifest = p.Plan.Manifest
			next.Manifest.Operation = manifest.Sign
			next.Manifest.Old = next.Manifest.Next
			next.Manifest.OldEpoch = root.Epoch
			next.Manifest.NextEpoch = root.Epoch
			next.Manifest.RootPoint = bytes.Clone(root.RootPoint[:])
			next.Manifest.ChainCode = bytes.Clone(root.ChainCode[:])
			next.Manifest.Path = []uint32{0, index}
			next.Manifest.Signers = slots
			if e = bindSyntheticPayment(&next.Manifest); e != nil {
				return SigningReport{}, e
			}
			if _, e = rand.Read(next.Manifest.SessionID[:]); e != nil {
				return SigningReport{}, tss.ErrIO
			}
			next.Manifest.Participants = nil
			for i, slot := range slots {
				member := next.Manifest.Old.Members[slot-1]
				next.Manifest.Participants = append(next.Manifest.Participants, manifest.RoleMember{NodeID: member.NodeID, RouteSlot: uint16(i + 1), OldSlot: slot, OldDealer: true})
			}
			if e = next.Manifest.ValidateTransport(); e != nil {
				return SigningReport{}, e
			}
			raw, e := json.Marshal(next.Manifest)
			if e != nil {
				return SigningReport{}, tss.ErrProtocol
			}
			next.ManifestFile = filepath.Join(next.Root, fmt.Sprintf("manifest-%x.json", next.Manifest.SessionID[:8]))
			if e = store.WritePublicExclusive(next.ManifestFile, raw); e != nil {
				return SigningReport{}, e
			}
			result, e := RunSigningPlan(ctx, binary, &next, root)
			if e != nil {
				return SigningReport{}, e
			}
			report.Sessions = append(report.Sessions, result)
		}
	}
	return report, nil
}

// Synthetic public prevouts are only an offline T04 fixture. T05 must supply
// real regtest funding; no Bitcoin node or balance is asserted here.
func bindSyntheticPayment(m *manifest.Manifest) error {
	root := bitcoin.PublicRoot{}
	copy(root.Point[:], m.RootPoint)
	copy(root.ChainCode[:], m.ChainCode)
	plan, e := bitcoin.DerivePath(root, m.Path)
	if e != nil {
		return e
	}
	out, e := bitcoin.BuildOutput(plan)
	if e != nil {
		return e
	}
	var txid chainhash.Hash
	if _, e = rand.Read(txid[:]); e != nil {
		return tss.ErrIO
	}
	p, e := bitcoin.BuildPayment(bitcoin.FundingUTXO{Outpoint: wire.OutPoint{Hash: txid, Index: 1}, AmountSat: 100000, Script: out.Script}, out.Script, out.Script, 50000, 2000)
	if e != nil {
		return e
	}
	m.Payment, e = bitcoin.EncodePaymentRequest(p)
	if e != nil {
		return e
	}
	h, e := bitcoin.PaymentHash(p)
	if e != nil {
		return e
	}
	m.MessageDigest = bytes.Clone(h[:])
	return nil
}
