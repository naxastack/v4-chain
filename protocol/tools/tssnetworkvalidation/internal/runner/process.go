package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	worker "github.com/dydxprotocol/v4-chain/protocol/tss/runtime"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
)

type boundedBuffer struct {
	mu        sync.Mutex
	b         bytes.Buffer
	max       int
	truncated bool
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	available := b.max - b.b.Len()
	if len(p) > available {
		b.truncated = true
		p = p[:available]
	}
	_, _ = b.b.Write(p)
	return n, nil
}
func (b *boundedBuffer) read() (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String(), b.truncated
}

type ProcessResult struct {
	PID, ExitCode  int
	Stdout, Stderr string
	Truncated      bool
}
type Process struct {
	cmd             *exec.Cmd
	done            chan struct{}
	waitErr         error
	stdout, stderr  *boundedBuffer
	node, readyFile string
	monitor         *processMonitor
}

func environment() []string {
	override := map[string]string{"GOWORK": "off", "GOTOOLCHAIN": "local", "GOPROXY": "off", "GOFLAGS": "-mod=readonly", "GOMAXPROCS": "2", "GOLOG_FILE": "", "GOLOG_URL": "", "GOLOG_OUTPUT": "stderr"}
	env := []string{}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if _, ok := override[key]; !ok {
			env = append(env, entry)
		}
	}
	for k, v := range override {
		env = append(env, k+"="+v)
	}
	return env
}
func validateBinary(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return tss.ErrConfig
	}
	st, e := os.Lstat(path)
	if e != nil {
		return errors.Join(tss.ErrIO, e)
	}
	if !st.Mode().IsRegular() || st.Mode()&0111 == 0 {
		return tss.ErrConfig
	}
	return nil
}
func start(ctx context.Context, binary string, args ...string) (*Process, error) {
	if err := validateBinary(binary); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = environment()
	cmd.WaitDelay = 6 * time.Second
	p := &Process{cmd: cmd, done: make(chan struct{}), stdout: &boundedBuffer{max: 1 << 20}, stderr: &boundedBuffer{max: 64 << 10}}
	cmd.Stdout, cmd.Stderr = p.stdout, p.stderr
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		return cmd.Process.Signal(os.Interrupt)
	}
	if err := cmd.Start(); err != nil {
		return nil, errors.Join(tss.ErrIO, err)
	}
	if dir, ok := ctx.Value(soakMonitorKey{}).(string); ok && len(args) > 0 && args[0] == "worker" {
		monitor, err := startProcessMonitor(cmd.Process, dir)
		if err != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return nil, err
		}
		p.monitor = monitor
	}
	go func() {
		p.waitErr = cmd.Wait()
		if p.monitor != nil {
			p.monitor.stop()
			<-p.monitor.done
		}
		close(p.done)
	}()
	return p, nil
}
func (p *Process) PID() int              { return p.cmd.Process.Pid }
func (p *Process) Done() <-chan struct{} { return p.done }
func (p *Process) Signal() error {
	select {
	case <-p.done:
		return nil
	default:
		return p.cmd.Process.Signal(os.Interrupt)
	}
}
func (p *Process) Kill() error {
	select {
	case <-p.done:
		return os.ErrProcessDone
	default:
		return p.cmd.Process.Kill()
	}
}
func (p *Process) Wait(ctx context.Context) (ProcessResult, error) {
	select {
	case <-p.done:
	case <-ctx.Done():
		return ProcessResult{}, ctx.Err()
	}
	out, ot := p.stdout.read()
	errText, et := p.stderr.read()
	result := ProcessResult{p.PID(), p.cmd.ProcessState.ExitCode(), out, errText, ot || et}
	if p.monitor != nil && p.monitor.err != nil {
		return result, p.monitor.err
	}
	if ot || et {
		return result, tss.ErrResource
	}
	var exit *exec.ExitError
	if p.waitErr != nil && !errors.As(p.waitErr, &exit) {
		return result, errors.Join(tss.ErrIO, p.waitErr)
	}
	return result, nil
}
func stopAll(processes []*Process) error {
	for _, p := range processes {
		_ = p.Signal()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	var err error
	for _, p := range processes {
		if _, e := p.Wait(ctx); e != nil {
			err = errors.Join(err, e)
			_ = p.Kill()
		}
	}
	last, cancelLast := context.WithTimeout(context.Background(), time.Second)
	defer cancelLast()
	for _, p := range processes {
		if _, e := p.Wait(last); e != nil {
			err = errors.Join(err, e)
		}
	}
	return err
}

// StopAll joins only children returned by StartPlan/StartWorker, never by name.
func StopAll(processes []*Process) error { return stopAll(processes) }
func StartWorker(ctx context.Context, binary string, plan *Plan, node, home string) (*Process, error) {
	if _, ok := plan.Manifest.Slot(node); !ok {
		return nil, tss.ErrConfig
	}
	ready := filepath.Join(plan.Root, fmt.Sprintf("ready-%s-%x.json", node, plan.Manifest.SessionID[:6]))
	p, err := start(ctx, binary, "worker", "--home", home, "--manifest", plan.ManifestFile, "--node-id", node, "--ready-out", ready)
	if err != nil {
		return nil, err
	}
	p.node, p.readyFile = node, ready
	return p, nil
}
func StartPlan(ctx context.Context, binary string, plan *Plan) ([]*Process, error) {
	var processes []*Process
	for _, role := range plan.Manifest.SortedParticipants() {
		p, e := StartWorker(ctx, binary, plan, role.NodeID, plan.Homes[role.NodeID])
		if e != nil {
			stopAll(processes)
			return nil, e
		}
		processes = append(processes, p)
	}
	return processes, nil
}
func WaitReady(ctx context.Context, plan *Plan, processes []*Process) error {
	hash, err := plan.Manifest.Digest()
	if err != nil {
		return err
	}
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	ready := map[int]bool{}
	for len(ready) < len(processes) {
		for _, p := range processes {
			select {
			case <-p.done:
				r, e := p.Wait(ctx)
				return errors.Join(tss.ErrProtocol, e, fmt.Errorf("worker %s exited before barrier with code %d stdout=%s stderr=%s", p.node, r.ExitCode, r.Stdout, r.Stderr))
			default:
			}
			if ready[p.PID()] {
				continue
			}
			raw, e := store.ReadPublic(p.readyFile, 65536)
			if errors.Is(e, os.ErrNotExist) {
				continue
			}
			if e != nil {
				return e
			}
			var s worker.PublicSummary
			if json.Unmarshal(raw, &s) != nil {
				return tss.ErrProtocol
			}
			slot, _ := plan.Manifest.Slot(p.node)
			member, _ := plan.Manifest.Route(slot)
			if s.PID != p.PID() || s.NodeID != p.node || s.Status != "ready" || s.PeerID != member.PeerID || s.ManifestHash != fmt.Sprintf("%x", hash) || s.SessionID != fmt.Sprintf("%x", plan.Manifest.SessionID) || s.Broadcasts != 1 {
				return tss.ErrProtocol
			}
			want := uint32(0)
			if slot == 2 {
				want = 1
			}
			if s.PrivateMessages != want {
				return tss.ErrProtocol
			}
			ready[p.PID()] = true
		}
		if len(ready) == len(processes) {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
	return nil
}
