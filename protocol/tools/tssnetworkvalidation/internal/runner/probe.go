// Package runner launches only its own validation children. It never loads keys.
package runner

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	worker "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
)

type Plan struct {
	Root, ManifestFile string
	Manifest           manifest.Manifest
	Homes              map[string]string
}
type BuildSource struct {
	GoVersion, Revision, Modified, BinarySHA256 string
	Race                                        bool
}
type Report struct {
	Status, StateRoot, ManifestHash, SessionID string
	Members                                    int
	ElapsedMillis                              int64
	Source                                     BuildSource
	Workers                                    []worker.PublicSummary
}

func source(binary string) (BuildSource, error) {
	var s BuildSource
	b, e := buildinfo.ReadFile(binary)
	if e != nil {
		return s, e
	}
	s.GoVersion = b.GoVersion
	for _, v := range b.Settings {
		if v.Key == "vcs.revision" {
			s.Revision = v.Value
		}
		if v.Key == "vcs.modified" {
			s.Modified = v.Value
		}
		if v.Key == "-race" && v.Value == "true" {
			s.Race = true
		}
	}
	f, e := os.Open(binary)
	if e != nil {
		return s, e
	}
	defer f.Close()
	hash := sha256.New()
	if _, e := io.Copy(hash, f); e != nil {
		return s, e
	}
	s.BinarySHA256 = fmt.Sprintf("%x", hash.Sum(nil))
	return s, nil
}
func BuildValidationBinary(ctx context.Context, goBinary, moduleRoot, output string) error {
	if err := validateBinary(goBinary); err != nil {
		return err
	}
	if !filepath.IsAbs(moduleRoot) || !filepath.IsAbs(output) {
		return tss.ErrConfig
	}
	if _, e := os.Lstat(output); !errors.Is(e, os.ErrNotExist) {
		return tss.ErrConfig
	}
	args := []string{"build", "-p=2", "-buildvcs=true", "-mod=readonly"}
	if os.Getenv("NAXA_TSS_WORKER_RACE") == "1" {
		args = append(args, "-race")
	}
	args = append(args, "-o", output, "./cmd/tss-network-validation")
	cmd := exec.CommandContext(ctx, goBinary, args...)
	cmd.Dir = moduleRoot
	cmd.Env = environment()
	out := &boundedBuffer{max: 64 << 10}
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Run(); err != nil {
		message, _ := out.read()
		return errors.Join(tss.ErrIO, fmt.Errorf("validation build failed: %s", message))
	}
	return validateBinary(output)
}
func NewPlan(ctx context.Context, binary, parent string, n int) (*Plan, error) {
	if n < 2 || n > 10 {
		return nil, fmt.Errorf("%w: runtime capacity not admitted", tss.ErrConfig)
	}
	if err := validateBinary(binary); err != nil {
		return nil, err
	}
	home, e := store.OpenHome(parent, false)
	if e != nil {
		return nil, e
	}
	home.Close()
	root, e := os.MkdirTemp(parent, "probe-")
	if e != nil {
		return nil, errors.Join(tss.ErrIO, e)
	}
	p := &Plan{Root: root, Homes: map[string]string{}}
	m := manifest.Manifest{Version: 1, Operation: manifest.Probe, Attempt: 1, NextEpoch: 1, ProtocolVersion: tss.TransportProtocolID, Limits: manifest.DefaultLimits()}
	m.NetworkID = sha256.Sum256([]byte("naxa/tss/isolated-loopback-validation/v1"))
	if _, e := rand.Read(m.SessionID[:]); e != nil {
		return nil, e
	}
	var listeners []net.Listener
	defer func() {
		for _, l := range listeners {
			l.Close()
		}
	}()
	for i := 0; i < n; i++ {
		node := string(rune('A' + i))
		path := filepath.Join(root, "node-"+node)
		p.Homes[node] = path
		publicOut := filepath.Join(root, "identity-"+node+".json")
		process, e := start(ctx, binary, "init-identity", "--home", path, "--public-out", publicOut)
		if e != nil {
			return nil, e
		}
		result, e := process.Wait(ctx)
		if e != nil {
			stopAll([]*Process{process})
			return nil, e
		}
		if result.ExitCode != 0 {
			return nil, fmt.Errorf("%w: identity child failed", tss.ErrIO)
		}
		raw, e := store.ReadPublic(publicOut, 4096)
		if e != nil {
			return nil, e
		}
		var descriptor store.Descriptor
		if json.Unmarshal(raw, &descriptor) != nil {
			return nil, tss.ErrProtocol
		}
		l, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			return nil, e
		}
		listeners = append(listeners, l)
		port := l.Addr().(*net.TCPAddr).Port
		member := manifest.Member{NodeID: node, Slot: uint16(i + 1), PeerID: descriptor.PeerID, IdentityPublic: descriptor.IdentityPublic, Addresses: []string{fmt.Sprintf("/ip4/127.0.0.1/tcp/%d", port)}}
		m.Next.Members = append(m.Next.Members, member)
		m.Participants = append(m.Participants, manifest.RoleMember{RouteSlot: uint16(i + 1), NodeID: node, NextSlot: uint16(i + 1), NewReceiver: true})
	}
	m.Next.RequiredSigners = 2
	p.Manifest = m
	if e := p.WriteManifest(); e != nil {
		return nil, e
	}
	return p, nil
}
func (p *Plan) WriteManifest() error {
	if e := p.Manifest.ValidateRuntime(); e != nil {
		return e
	}
	raw, e := json.Marshal(p.Manifest)
	if e != nil {
		return e
	}
	if len(raw) > manifest.MaxManifestBytes {
		return tss.ErrResource
	}
	p.ManifestFile = filepath.Join(p.Root, fmt.Sprintf("manifest-%x.json", p.Manifest.SessionID[:8]))
	return store.WritePublicExclusive(p.ManifestFile, raw)
}
func RunProbe(ctx context.Context, binary, parent string, n int) (Report, error) {
	started := time.Now()
	p, e := NewPlan(ctx, binary, parent, n)
	if e != nil {
		return Report{}, e
	}
	r, e := RunPlan(ctx, binary, p)
	r.ElapsedMillis = time.Since(started).Milliseconds()
	return r, e
}
func RunPlan(ctx context.Context, binary string, p *Plan) (report Report, retErr error) {
	processes, e := StartPlan(ctx, binary, p)
	if e != nil {
		return report, e
	}
	defer func() {
		retErr = errors.Join(retErr, stopAll(processes))
		if retErr != nil {
			report = Report{}
		}
	}()
	if e := WaitReady(ctx, p, processes); e != nil {
		return report, e
	}
	// The barrier controls lifecycle only. Each child has already verified its
	// certificate and private-delivery conditions before publishing ready.
	for _, process := range processes {
		if e := process.Signal(); e != nil {
			return report, errors.Join(tss.ErrIO, e)
		}
	}
	hash, e := p.Manifest.Digest()
	if e != nil {
		return report, e
	}
	src, e := source(binary)
	if e != nil {
		return report, e
	}
	report = Report{Status: "completed", StateRoot: p.Root, ManifestHash: fmt.Sprintf("%x", hash), SessionID: fmt.Sprintf("%x", p.Manifest.SessionID), Members: len(processes), Source: src}
	for _, process := range processes {
		result, e := process.Wait(ctx)
		if e != nil {
			return report, e
		}
		if result.ExitCode != 0 {
			return report, fmt.Errorf("%w: worker %s exited %d: %s", tss.ErrProtocol, process.node, result.ExitCode, result.Stderr)
		}
		var summary worker.PublicSummary
		dec := json.NewDecoder(bytesReader(result.Stdout))
		dec.DisallowUnknownFields()
		if dec.Decode(&summary) != nil {
			return report, tss.ErrProtocol
		}
		var extra any
		if dec.Decode(&extra) != io.EOF {
			return report, tss.ErrProtocol
		}
		slot, _ := p.Manifest.Slot(process.node)
		member, _ := p.Manifest.Route(slot)
		want := uint32(0)
		if slot == 2 {
			want = 1
		}
		if summary.PID != process.PID() || summary.NodeID != process.node || summary.PeerID != member.PeerID || summary.ManifestHash != report.ManifestHash || summary.SessionID != report.SessionID || summary.Status != "completed" || summary.Broadcasts != 1 || summary.PrivateMessages != want || summary.AfterFD > summary.BeforeFD || summary.GoroutinesAfter > summary.GoroutinesBefore || summary.OwnedTasksAfter != 0 || summary.ConnectionsReady > 20 || summary.StreamsReady > 40 || summary.PeakRSSBytes > 256<<20 || summary.GoroutinesReady > 256 || summary.Journal.DBBytes > 32<<20 {
			return report, tss.ErrProtocol
		}
		report.Workers = append(report.Workers, summary)
	}
	if e := ctx.Err(); e != nil {
		return report, e
	}
	return report, nil
}
func bytesReader(s string) io.Reader { return strings.NewReader(s) }
func SaveReport(path string, r Report) error {
	raw, e := json.MarshalIndent(r, "", "  ")
	if e != nil {
		return e
	}
	return store.WritePublicExclusive(path, append(raw, '\n'))
}
