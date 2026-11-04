package runner

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	worker "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"io"
	"os"
	"path/filepath"
	"time"
)

type DKGPlan struct {
	Plan     *Plan
	AuthFile string
}
type DKGReport struct {
	Status, StateRoot, ManifestHash, SessionID string
	Members, RequiredSigners                   int
	ElapsedMillis                              int64
	Source                                     BuildSource
	Workers                                    []worker.DKGSummary
}

func NewDKGPlan(ctx context.Context, binary, parent string, n, threshold int) (*DKGPlan, error) {
	if n < 2 || n > 4 || threshold < 2 || threshold > n {
		return nil, tss.ErrConfig
	}
	// Reuse only the identity/port allocator. The temporary Probe manifest is
	// never executed and cannot contain secret material.
	p, e := NewPlan(ctx, binary, parent, n)
	if e != nil {
		return nil, e
	}
	p.Manifest.Operation = manifest.DKG
	p.Manifest.Next.RequiredSigners = uint16(threshold)
	p.Manifest.Limits.ProbeMS = 60000
	if _, e = rand.Read(p.Manifest.SessionID[:]); e != nil {
		return nil, tss.ErrIO
	}
	auth := make([]dkg.AuthDescriptor, n)
	for i, v := range p.Manifest.Next.Members {
		path := filepath.Join(p.Root, "auth-"+v.NodeID+".json")
		child, e := start(ctx, binary, "init-dkg", "--home", p.Homes[v.NodeID], "--node-id", v.NodeID, "--network-id", fmt.Sprintf("%x", p.Manifest.NetworkID), "--public-out", path)
		if e != nil {
			return nil, e
		}
		result, e := child.Wait(ctx)
		if e != nil {
			_ = stopAll([]*Process{child})
			return nil, e
		}
		if result.ExitCode != 0 {
			return nil, tss.ErrProtocol
		}
		raw, e := store.ReadPublic(path, 2048)
		if e != nil {
			return nil, e
		}
		if e = json.Unmarshal(raw, &auth[i]); e != nil {
			return nil, tss.ErrProtocol
		}
		if e = auth[i].Validate(); e != nil {
			return nil, e
		}
		p.Manifest.Next.Members[i].DKGAuthPublic = append([]byte(nil), auth[i].AuthPublic[:]...)
	}
	if e = dkg.ValidateAuth(p.Manifest, auth); e != nil {
		return nil, e
	}
	if e = p.WriteManifest(); e != nil {
		return nil, e
	}
	authFile := filepath.Join(p.Root, "auth-descriptors.json")
	raw, e := json.Marshal(auth)
	if e != nil {
		return nil, tss.ErrProtocol
	}
	if e = store.WritePublicExclusive(authFile, raw); e != nil {
		return nil, e
	}
	return &DKGPlan{p, authFile}, nil
}
func StartDKGWorker(ctx context.Context, binary string, p *DKGPlan, node string) (*Process, error) {
	if _, ok := p.Plan.Manifest.Slot(node); !ok {
		return nil, tss.ErrConfig
	}
	ready := filepath.Join(p.Plan.Root, fmt.Sprintf("dkg-ready-%s-%x.json", node, p.Plan.Manifest.SessionID[:6]))
	child, e := start(ctx, binary, "worker", "--home", p.Plan.Homes[node], "--manifest", p.Plan.ManifestFile, "--node-id", node, "--auth-descriptors", p.AuthFile, "--ready-out", ready)
	if e != nil {
		return nil, e
	}
	child.node = node
	child.readyFile = ready
	return child, nil
}
func checkDKGSummary(p *DKGPlan, child *Process, s worker.DKGSummary, status string) error {
	hash, e := p.Plan.Manifest.Digest()
	if e != nil {
		return e
	}
	slot, ok := p.Plan.Manifest.Slot(child.node)
	if !ok {
		return tss.ErrAuth
	}
	member, _ := p.Plan.Manifest.Route(slot)
	r := s.Resources
	if r.PID != child.PID() || r.NodeID != child.node || r.PeerID != member.PeerID || r.ManifestHash != fmt.Sprintf("%x", hash) || r.SessionID != fmt.Sprintf("%x", p.Plan.Manifest.SessionID) || r.Status != status || s.KeygenCount != 1 {
		return tss.ErrProtocol
	}
	cert, e := dkg.DecodeActivation(s.ActivationCertificate)
	if e != nil {
		return e
	}
	h, e := cert.Manifest.Digest()
	if e != nil || h != hash {
		return tss.ErrAuth
	}
	a, e := cert.Root.Digest()
	if e != nil {
		return e
	}
	b, e := s.Root.Digest()
	if e != nil || a != b {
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
func WaitDKGReady(ctx context.Context, p *DKGPlan, children []*Process) error {
	seen := map[int]bool{}
	var digest [32]byte
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for len(seen) < len(children) {
		for _, child := range children {
			select {
			case <-child.Done():
				result, _ := child.Wait(ctx)
				return fmt.Errorf("%w: DKG worker %s exited before barrier (exit=%d reason=%s)", tss.ErrProtocol, child.node, result.ExitCode, result.Stderr)
			default:
			}
			if seen[child.PID()] {
				continue
			}
			raw, e := store.ReadPublic(child.readyFile, 65536)
			if errors.Is(e, os.ErrNotExist) {
				continue
			}
			if e != nil {
				return e
			}
			var s worker.DKGSummary
			if e = json.Unmarshal(raw, &s); e != nil {
				return tss.ErrProtocol
			}
			if e = checkDKGSummary(p, child, s, "ready"); e != nil {
				return e
			}
			d, e := s.Root.Digest()
			if e != nil {
				return e
			}
			if len(seen) > 0 && d != digest {
				return tss.ErrConflict
			}
			digest = d
			seen[child.PID()] = true
		}
		if len(seen) == len(children) {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
	return nil
}
func RunDKGPlan(ctx context.Context, binary string, p *DKGPlan) (report DKGReport, retErr error) {
	var children []*Process
	defer func() {
		retErr = errors.Join(retErr, stopAll(children))
		if retErr != nil {
			report = DKGReport{}
		}
	}()
	for _, v := range p.Plan.Manifest.SortedParticipants() {
		child, e := StartDKGWorker(ctx, binary, p, v.NodeID)
		if e != nil {
			return report, e
		}
		children = append(children, child)
	}
	if e := WaitDKGReady(ctx, p, children); e != nil {
		return report, e
	}
	for _, c := range children {
		if e := c.Signal(); e != nil {
			return report, tss.ErrIO
		}
	}
	src, e := source(binary)
	if e != nil {
		return report, e
	}
	hash, e := p.Plan.Manifest.Digest()
	if e != nil {
		return report, e
	}
	report = DKGReport{Status: "completed", StateRoot: p.Plan.Root, ManifestHash: fmt.Sprintf("%x", hash), SessionID: fmt.Sprintf("%x", p.Plan.Manifest.SessionID), Members: len(children), RequiredSigners: int(p.Plan.Manifest.Next.RequiredSigners), Source: src}
	for _, child := range children {
		result, e := child.Wait(ctx)
		if e != nil {
			return report, e
		}
		if result.ExitCode != 0 {
			return report, fmt.Errorf("%w: DKG worker %s exit=%d reason=%s", tss.ErrProtocol, child.node, result.ExitCode, result.Stderr)
		}
		var s worker.DKGSummary
		dec := json.NewDecoder(bytesReader(result.Stdout))
		dec.DisallowUnknownFields()
		if e = dec.Decode(&s); e != nil {
			return report, tss.ErrProtocol
		}
		var extra any
		if dec.Decode(&extra) != io.EOF {
			return report, tss.ErrProtocol
		}
		if e = checkDKGSummary(p, child, s, "completed"); e != nil {
			return report, e
		}
		report.Workers = append(report.Workers, s)
	}
	if e := ctx.Err(); e != nil {
		return report, e
	}
	return report, nil
}
func RunDKG(ctx context.Context, binary, parent string, n, threshold int) (DKGReport, error) {
	started := time.Now()
	p, e := NewDKGPlan(ctx, binary, parent, n, threshold)
	if e != nil {
		return DKGReport{}, e
	}
	report, e := RunDKGPlan(ctx, binary, p)
	report.ElapsedMillis = time.Since(started).Milliseconds()
	return report, e
}
