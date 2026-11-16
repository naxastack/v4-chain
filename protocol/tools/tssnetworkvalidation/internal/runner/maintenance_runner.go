package runner

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	worker "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"io"
	"os"
	"path/filepath"
	"time"
)

type MaintenancePlan struct {
	Plan        *Plan
	History     maintenance.History
	HistoryFile string
}
type MaintenanceSessionReport struct {
	Manifest   manifest.Manifest
	Workers    []worker.MaintenanceSummary
	Signatures []SigningSessionReport
}
type MaintenanceReport struct {
	Status, Scenario, StateRoot string
	Source                      BuildSource
	DKG                         DKGReport
	Sessions                    []MaintenanceSessionReport
}

func checkMaintenanceSummary(p *MaintenancePlan, c *Process, s worker.MaintenanceSummary, status string) error {
	hash, e := p.Plan.Manifest.Digest()
	if e != nil {
		return e
	}
	slot, ok := p.Plan.Manifest.Slot(c.node)
	if !ok {
		return tss.ErrAuth
	}
	member, _ := p.Plan.Manifest.Route(slot)
	r := s.Resources
	if r.PID != c.PID() || r.NodeID != c.node || r.PeerID != member.PeerID || r.Status != status || r.ManifestHash != fmt.Sprintf("%x", hash) || r.SessionID != fmt.Sprintf("%x", p.Plan.Manifest.SessionID) {
		return tss.ErrAuth
	}
	old, e := p.History.Current()
	if e != nil {
		return e
	}
	current, e := s.History.Current()
	if e != nil {
		return e
	}
	if len(s.History.Steps) != len(p.History.Steps)+1 || old.RootID != current.RootID || current.Epoch != old.Epoch+1 {
		return tss.ErrConflict
	}
	prefix := s.History
	prefix.Steps = prefix.Steps[:len(p.History.Steps)]
	a, e := prefix.Canonical()
	if e != nil {
		return e
	}
	b, e := p.History.Canonical()
	if e != nil || !bytes.Equal(a, b) {
		return tss.ErrConflict
	}
	last := s.History.Steps[len(s.History.Steps)-1]
	bound, e := last.Manifest.Digest()
	if e != nil || bound != hash {
		return tss.ErrAuth
	}
	expected := "retired"
	for _, role := range p.Plan.Manifest.Participants {
		if role.NodeID == c.node && role.NewReceiver {
			expected = "active"
		}
	}
	if s.State != expected {
		return tss.ErrConflict
	}
	if r.GoroutinesReady > 256 || r.ConnectionsReady > 20 || r.StreamsReady > 40 || s.MaxSDKStepMillis > 2000 {
		return tss.ErrResource
	}
	if status == "completed" && (r.AfterFD > r.BeforeFD || r.GoroutinesAfter > r.GoroutinesBefore || r.OwnedTasksAfter != 0 || r.PeakRSSBytes > 256<<20 || r.Journal.DBBytes > 32<<20 || r.CloseMillis > 5000) {
		return tss.ErrResource
	}
	return nil
}
func RunMaintenancePlan(ctx context.Context, binary string, p *MaintenancePlan) (report MaintenanceSessionReport, retErr error) {
	var children []*Process
	defer func() {
		retErr = errors.Join(retErr, stopAll(children))
		if retErr != nil {
			report = MaintenanceSessionReport{}
		}
	}()
	for _, role := range p.Plan.Manifest.SortedParticipants() {
		ready := filepath.Join(p.Plan.Root, fmt.Sprintf("maintenance-ready-%s-%x.json", role.NodeID, p.Plan.Manifest.SessionID[:8]))
		c, e := start(ctx, binary, "worker", "--home", p.Plan.Homes[role.NodeID], "--manifest", p.Plan.ManifestFile, "--node-id", role.NodeID, "--epoch-history", p.HistoryFile, "--ready-out", ready)
		if e != nil {
			return report, e
		}
		c.node = role.NodeID
		c.readyFile = ready
		children = append(children, c)
	}
	seen := map[int]bool{}
	var digest [32]byte
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for len(seen) < len(children) {
		for _, c := range children {
			select {
			case <-c.Done():
				r, _ := c.Wait(ctx)
				return report, fmt.Errorf("%w: maintenance %s exited before barrier exit=%d reason=%s", tss.ErrProtocol, c.node, r.ExitCode, r.Stderr)
			default:
			}
			if seen[c.PID()] {
				continue
			}
			raw, e := store.ReadPublic(c.readyFile, maintenance.MaxHistoryBytes+65536)
			if errors.Is(e, os.ErrNotExist) {
				continue
			}
			if e != nil {
				return report, e
			}
			var s worker.MaintenanceSummary
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if dec.Decode(&s) != nil {
				return report, tss.ErrProtocol
			}
			var extra any
			if dec.Decode(&extra) != io.EOF {
				return report, tss.ErrProtocol
			}
			if e = checkMaintenanceSummary(p, c, s, "ready"); e != nil {
				return report, e
			}
			current, e := s.History.Current()
			if e != nil {
				return report, e
			}
			d, e := maintenance.Digest(current)
			if e != nil {
				return report, e
			}
			if len(seen) > 0 && d != digest {
				return report, tss.ErrConflict
			}
			digest = d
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
	report.Manifest = p.Plan.Manifest
	for _, c := range children {
		result, e := c.Wait(ctx)
		if e != nil {
			return report, e
		}
		if result.ExitCode != 0 {
			return report, fmt.Errorf("%w: maintenance %s exit=%d reason=%s", tss.ErrProtocol, c.node, result.ExitCode, result.Stderr)
		}
		var s worker.MaintenanceSummary
		dec := json.NewDecoder(bytesReader(result.Stdout))
		dec.DisallowUnknownFields()
		if dec.Decode(&s) != nil {
			return report, tss.ErrProtocol
		}
		var extra any
		if dec.Decode(&extra) != io.EOF {
			return report, tss.ErrProtocol
		}
		if e = checkMaintenanceSummary(p, c, s, "completed"); e != nil {
			return report, e
		}
		report.Workers = append(report.Workers, s)
	}
	if e := ctx.Err(); e != nil {
		return report, e
	}
	return report, nil
}

func addJoiners(ctx context.Context, binary, parent string, p *Plan) ([]manifest.Member, error) {
	extra, e := NewPlan(ctx, binary, parent, 3)
	if e != nil {
		return nil, e
	}
	members := extra.Manifest.Next.Members
	for i := range members {
		v := &members[i]
		oldName := v.NodeID
		v.NodeID = fmt.Sprintf("J%03d", i+1)
		p.Homes[v.NodeID] = extra.Homes[oldName]
		path := filepath.Join(extra.Root, "auth-"+v.NodeID+".json")
		c, e := start(ctx, binary, "init-dkg", "--home", p.Homes[v.NodeID], "--node-id", v.NodeID, "--network-id", fmt.Sprintf("%x", p.Manifest.NetworkID), "--public-out", path)
		if e != nil {
			return nil, e
		}
		result, e := c.Wait(ctx)
		if e != nil {
			_ = stopAll([]*Process{c})
			return nil, e
		}
		if result.ExitCode != 0 {
			return nil, tss.ErrProtocol
		}
		raw, e := store.ReadPublic(path, 2048)
		if e != nil {
			return nil, e
		}
		var auth dkg.AuthDescriptor
		if json.Unmarshal(raw, &auth) != nil || auth.Validate() != nil || auth.NodeID != v.NodeID || auth.PeerID != v.PeerID || auth.NetworkID != p.Manifest.NetworkID {
			return nil, tss.ErrAuth
		}
		v.DKGAuthPublic = bytes.Clone(auth.AuthPublic[:])
	}
	return members, nil
}

func signCurrentMatrix(ctx context.Context, binary string, p *Plan, h maintenance.History) ([]SigningSessionReport, error) {
	current, e := h.Current()
	if e != nil {
		return nil, e
	}
	var reports []SigningSessionReport
	n := len(current.Committee.Members)
	required := int(current.Required)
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
			next := *p
			next.Manifest = p.Manifest
			next.Manifest.Operation = manifest.Sign
			next.Manifest.Old = current.Committee
			next.Manifest.Next = current.Committee
			next.Manifest.OldEpoch = current.Epoch
			next.Manifest.NextEpoch = current.Epoch
			next.Manifest.RootPoint = bytes.Clone(current.RootPoint[:])
			next.Manifest.ChainCode = bytes.Clone(current.ChainCode[:])
			next.Manifest.Path = []uint32{0, index}
			next.Manifest.Signers = slots
			if e = bindSyntheticPayment(&next.Manifest); e != nil {
				return nil, e
			}
			if _, e = rand.Read(next.Manifest.SessionID[:]); e != nil {
				return nil, tss.ErrIO
			}
			next.Manifest.Participants = nil
			for i, slot := range slots {
				member := current.Committee.Members[slot-1]
				next.Manifest.Participants = append(next.Manifest.Participants, manifest.RoleMember{NodeID: member.NodeID, RouteSlot: uint16(i + 1), OldDealer: true, OldSlot: slot})
			}
			raw, e := json.Marshal(next.Manifest)
			if e != nil {
				return nil, tss.ErrProtocol
			}
			next.ManifestFile = filepath.Join(next.Root, fmt.Sprintf("manifest-%x.json", next.Manifest.SessionID[:8]))
			if e = store.WritePublicExclusive(next.ManifestFile, raw); e != nil {
				return nil, e
			}
			r, e := RunSigningPlan(ctx, binary, &next, h.Initial.Root)
			if e != nil {
				return nil, e
			}
			reports = append(reports, r)
		}
	}
	return reports, nil
}

func RunMaintenanceValidation(ctx context.Context, binary, parent, scenario string) (report MaintenanceReport, retErr error) {
	return runMaintenanceValidation(ctx, binary, parent, scenario, nil)
}

// Hooks carry only public chain fixtures. They never access local key stores.
type maintenanceHooks struct {
	Before func(context.Context, *Plan, maintenance.History, int) error
	After  func(context.Context, *Plan, maintenance.History, int, *MaintenanceSessionReport) error
}

func runMaintenanceValidation(ctx context.Context, binary, parent, scenario string, hooks *maintenanceHooks) (report MaintenanceReport, retErr error) {
	type step struct {
		members  []int
		required int
		refresh  bool
	}
	initialN := 3
	var steps []step
	switch scenario {
	case "refresh3":
		steps = []step{{[]int{0, 1, 2}, 2, true}}
	case "two-refreshes":
		steps = []step{{[]int{0, 1, 2}, 2, true}, {[]int{0, 1, 2}, 2, true}}
	case "refresh4":
		initialN = 4
		steps = []step{{[]int{0, 1, 2, 3}, 2, true}}
	case "replace":
		steps = []step{{[]int{0, 1, 3}, 2, false}}
	case "all-new":
		steps = []step{{[]int{3, 4, 5}, 2, false}}
	case "grow-shrink":
		steps = []step{{[]int{0, 1, 2, 3}, 2, false}, {[]int{0, 1, 2}, 2, false}}
	case "threshold-grow-shrink":
		steps = []step{{[]int{0, 1, 2, 3}, 3, false}, {[]int{0, 1, 2}, 2, false}}
	case "threshold-same":
		steps = []step{{[]int{0, 1, 2}, 3, false}, {[]int{0, 1, 2}, 2, false}}
	case "continuous-rejoin":
		initialN = 4
		steps = []step{{[]int{0, 1, 2, 3}, 2, true}, {[]int{0, 1, 2}, 2, false}, {[]int{0, 1, 3}, 2, false}, {[]int{0, 1, 2, 3}, 3, false}, {[]int{0, 1, 2}, 2, false}}
	default:
		return report, tss.ErrConfig
	}
	p, e := NewDKGPlan(ctx, binary, parent, initialN, 2)
	if e != nil {
		return report, e
	}
	initial, e := RunDKGPlan(ctx, binary, p)
	if e != nil {
		return report, e
	}
	cert, e := dkg.DecodeActivation(initial.Workers[0].ActivationCertificate)
	if e != nil {
		return report, e
	}
	h := maintenance.History{Initial: cert}
	available := append([]manifest.Member(nil), p.Plan.Manifest.Next.Members...)
	if initialN == 3 {
		join, e := addJoiners(ctx, binary, parent, p.Plan)
		if e != nil {
			return report, e
		}
		available = append(available, join...)
	}
	report = MaintenanceReport{Status: "completed", Scenario: scenario, StateRoot: p.Plan.Root, DKG: initial}
	report.Source, e = source(binary)
	if e != nil {
		return MaintenanceReport{}, e
	}
	for stepIndex, spec := range steps {
		if hooks != nil && hooks.Before != nil {
			if e = hooks.Before(ctx, p.Plan, h, stepIndex); e != nil {
				return MaintenanceReport{}, e
			}
		}
		old, e := h.Current()
		if e != nil {
			return MaintenanceReport{}, e
		}
		next := *p.Plan
		next.Manifest = p.Plan.Manifest
		m := &next.Manifest
		m.Operation = manifest.Reshare
		if spec.refresh {
			m.Operation = manifest.Refresh
		}
		m.Old = old.Committee
		m.OldEpoch = old.Epoch
		m.NextEpoch = old.Epoch + 1
		m.RootPoint = bytes.Clone(old.RootPoint[:])
		m.ChainCode = bytes.Clone(old.ChainCode[:])
		m.Next = manifest.Committee{RequiredSigners: uint16(spec.required)}
		m.Participants = nil
		for i, index := range spec.members {
			member := available[index]
			member.Slot = uint16(i + 1)
			m.Next.Members = append(m.Next.Members, member)
		}
		for _, member := range m.Old.Members {
			role := manifest.RoleMember{RouteSlot: uint16(len(m.Participants) + 1), NodeID: member.NodeID, OldSlot: member.Slot, OldDealer: true}
			for _, v := range m.Next.Members {
				if v.NodeID == role.NodeID {
					role.NewReceiver = true
					role.NextSlot = v.Slot
				}
			}
			m.Participants = append(m.Participants, role)
		}
		for _, member := range m.Next.Members {
			found := false
			for _, r := range m.Participants {
				if r.NodeID == member.NodeID {
					found = true
				}
			}
			if !found {
				m.Participants = append(m.Participants, manifest.RoleMember{RouteSlot: uint16(len(m.Participants) + 1), NodeID: member.NodeID, NextSlot: member.Slot, NewReceiver: true})
			}
		}
		if _, e = rand.Read(m.SessionID[:]); e != nil {
			return MaintenanceReport{}, tss.ErrIO
		}
		if e = m.ValidateTransport(); e != nil {
			return MaintenanceReport{}, e
		}
		raw, e := json.Marshal(m)
		if e != nil {
			return MaintenanceReport{}, e
		}
		next.ManifestFile = filepath.Join(next.Root, fmt.Sprintf("manifest-%x.json", m.SessionID[:8]))
		if e = store.WritePublicExclusive(next.ManifestFile, raw); e != nil {
			return MaintenanceReport{}, e
		}
		historyFile := filepath.Join(next.Root, fmt.Sprintf("history-%x.json", m.SessionID[:8]))
		raw, e = h.Canonical()
		if e != nil {
			return MaintenanceReport{}, e
		}
		if e = store.WritePublicExclusive(historyFile, raw); e != nil {
			return MaintenanceReport{}, e
		}
		result, e := RunMaintenancePlan(ctx, binary, &MaintenancePlan{Plan: &next, History: h, HistoryFile: historyFile})
		if e != nil {
			return MaintenanceReport{}, e
		}
		h = result.Workers[0].History
		if hooks == nil {
			result.Signatures, e = signCurrentMatrix(ctx, binary, &next, h)
			if e != nil {
				return MaintenanceReport{}, e
			}
		} else if hooks.After != nil {
			if e = hooks.After(ctx, &next, h, stepIndex, &result); e != nil {
				return MaintenanceReport{}, e
			}
		}
		report.Sessions = append(report.Sessions, result)
	}
	return report, nil
}
