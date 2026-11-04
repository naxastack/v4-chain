// Package p2p preserves the historical process-isolated validation only.
// Only isolated regtest with explicitly configured loopback peers is admitted.
package p2p

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
)

const maxFrame = 6 << 20
const maxBlock = 4_000_000

type Config struct {
	Binary, StateRoot, StateName string
	Peers                        []string
}
type request struct {
	Version int
	ID      uint64
	Op      string
	Height  int64
	Hash    string
}
type response struct {
	Version          int
	ID               uint64
	Error, Hash      string
	Raw              []byte
	Headers, Filters uint32
}

type Source struct {
	mu         sync.Mutex
	cmd        *exec.Cmd
	unit       string
	in         io.WriteCloser
	out        *bufio.Reader
	wait       chan error
	lock       *os.File
	id         uint64
	closed     bool
	closing    chan struct{}
	stopSignal sync.Once
	stopErr    error
	history    *p2psource.History
}

var quarantined sync.Map // Keep exclusive locks when an owner cannot be reaped.

func validatePeers(peers []string) error {
	if len(peers) < 1 || len(peers) > 2 {
		return errors.New("one or two explicit peers required")
	}
	seen := map[string]bool{}
	for _, peer := range peers {
		host, port, err := net.SplitHostPort(peer)
		n, e := strconv.Atoi(port)
		if err != nil || e != nil || n < 1 || n > 65535 || !net.ParseIP(host).IsLoopback() || seen[peer] {
			return errors.New("invalid or duplicate loopback peer")
		}
		seen[peer] = true
	}
	return nil
}

func validateState(root string) error {
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil || real != abs || root != abs {
		return errors.New("absolute, non-symlink state mount required")
	}
	st, err := os.Stat(root)
	if err != nil {
		return err
	}
	info, ok := st.Sys().(*syscall.Stat_t)
	if !ok || !st.IsDir() || st.Mode().Perm() != 0700 || info.Uid != uint32(os.Geteuid()) {
		return errors.New("private owned state mount required")
	}
	var fs, parent syscall.Statfs_t
	if err := syscall.Statfs(root, &fs); err != nil {
		return err
	}
	if err := syscall.Statfs(filepath.Dir(root), &parent); err != nil {
		return err
	}
	if fs.Type != 0x01021994 || fs.Fsid == parent.Fsid || fs.Bsize <= 0 || fs.Blocks == 0 || fs.Blocks > uint64((1<<30)/fs.Bsize) || fs.Flags&14 != 14 {
		return errors.New("dedicated tmpfs <=1GiB with nosuid,nodev,noexec required")
	}
	return nil
}

func Open(ctx context.Context, c Config) (*Source, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validatePeers(c.Peers); err != nil {
		return nil, err
	}
	if err := validateState(c.StateRoot); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(c.Binary) {
		return nil, errors.New("absolute helper binary required")
	}
	st, err := os.Stat(c.Binary)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0111 == 0 || st.Mode().Perm()&0022 != 0 {
		return nil, errors.New("unsafe helper executable")
	}
	lock, err := os.OpenFile(filepath.Join(c.StateRoot, "observer.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, errors.New("state mount already in use")
	}
	fail := func(e error) (*Source, error) { lock.Close(); return nil, e }
	name := c.StateName
	if name == "" {
		name = "neutrino"
	}
	if name == "." || name == ".." || strings.ContainsAny(name, "/\\") || len(name) > 80 {
		return fail(errors.New("invalid state name"))
	}
	state := filepath.Join(c.StateRoot, name)
	if err := os.MkdirAll(state, 0700); err != nil {
		return fail(err)
	}
	real, err := filepath.EvalSymlinks(state)
	if err != nil || real != state {
		return fail(errors.New("state child symlink refused"))
	}
	var token [12]byte
	if _, err := rand.Read(token[:]); err != nil {
		return fail(err)
	}
	unit := "naxa-btc-helper-" + hex.EncodeToString(token[:]) + ".service"
	args := []string{"--user", "--quiet", "--pipe", "--wait", "--collect", "--unit=" + unit, "--property=MemoryMax=512M", "--property=MemorySwapMax=0", "--property=TasksMax=64", "--property=KillMode=control-group", "--property=TimeoutStopSec=5s", "--property=RuntimeMaxSec=15min", c.Binary, "--state-dir=" + state, "--peers=" + strings.Join(c.Peers, ",")}
	cmd := exec.Command("systemd-run", args...)
	in, err := cmd.StdinPipe()
	if err != nil {
		return fail(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return fail(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return fail(err)
	}
	s := &Source{cmd: cmd, unit: unit, in: in, out: bufio.NewReader(out), wait: make(chan error, 1), lock: lock, closing: make(chan struct{})}
	s.history = p2psource.NewHistory(s)
	go func() { s.wait <- cmd.Wait() }()
	if _, err := s.call(ctx, request{Op: "status"}); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func decodeResponse(r io.Reader, id uint64) (response, error) {
	var out response
	reader := bufio.NewReader(io.LimitReader(r, maxFrame+1))
	raw, err := reader.ReadBytes('\n')
	if err != nil {
		return out, err
	}
	if len(raw) > maxFrame {
		return out, errors.New("helper frame limit")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return out, err
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return out, errors.New("trailing helper response")
	}
	if out.Version != 1 || out.ID != id {
		return out, errors.New("helper response version/id mismatch")
	}
	if out.Error != "" {
		return out, fmt.Errorf("helper: %s", out.Error)
	}
	if len(out.Raw) > maxBlock {
		return out, errors.New("helper block limit")
	}
	return out, nil
}

func (s *Source) call(ctx context.Context, req request) (response, error) {
	if !s.mu.TryLock() {
		return response{}, errors.New("P2P request already in flight")
	}
	defer s.mu.Unlock()
	if s.closed || s.in == nil {
		return response{}, errors.New("P2P source closed")
	}
	if err := ctx.Err(); err != nil {
		return response{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	s.id++
	req.ID = s.id
	req.Version = 1
	type result struct {
		v   response
		err error
	}
	done := make(chan result, 1)
	go func() {
		err := json.NewEncoder(s.in).Encode(req)
		var v response
		if err == nil {
			v, err = decodeResponse(s.out, req.ID)
		}
		done <- result{v, err}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			s.closeLocked()
		}
		return r.v, r.err
	case <-ctx.Done():
		s.closeLocked()
		return response{}, ctx.Err()
	case <-s.closing:
		s.closeLocked()
		return response{}, errors.New("P2P source closing")
	}
}

func (s *Source) closeLocked() error {
	if s.closed {
		return s.stopErr
	}
	s.closed = true
	if s.in != nil {
		_ = s.in.Close()
	}
	if s.cmd == nil {
		if s.lock != nil {
			s.lock.Close()
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	err := exec.CommandContext(ctx, "systemctl", "--user", "stop", s.unit).Run()
	cancel()
	if err != nil {
		ctx, cancel = context.WithTimeout(context.Background(), 3*time.Second)
		_ = exec.CommandContext(ctx, "systemctl", "--user", "kill", "--signal=KILL", "--kill-whom=all", s.unit).Run()
		cancel()
	}
	select {
	case <-s.wait:
		if s.lock != nil {
			_ = s.lock.Close()
		}
		return nil
	case <-time.After(5 * time.Second):
		s.stopErr = errors.New("helper not reaped; state lock retained")
		quarantined.Store(s.unit, s)
		return s.stopErr
	}
}
func (s *Source) Close() error {
	s.stopSignal.Do(func() {
		if s.closing != nil {
			close(s.closing)
		}
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closeLocked()
}
func (s *Source) Hash(ctx context.Context, height int64) (chainhash.Hash, error) {
	if height < 0 || height > int64(^uint32(0)) {
		return chainhash.Hash{}, errors.New("invalid height")
	}
	r, err := s.call(ctx, request{Op: "hash", Height: height})
	if err != nil {
		return chainhash.Hash{}, err
	}
	h, err := chainhash.NewHashFromStr(r.Hash)
	if err != nil {
		return chainhash.Hash{}, err
	}
	return *h, nil
}
func (s *Source) Block(ctx context.Context, hash chainhash.Hash) ([]byte, error) {
	r, err := s.call(ctx, request{Op: "block", Hash: hash.String()})
	if err != nil {
		return nil, err
	}
	if _, _, err := scan.InspectBlock(r.Raw, hash); err != nil {
		return nil, err
	}
	return r.Raw, nil
}
func (s *Source) Locate(context.Context, chainhash.Hash) (scan.Located, error) {
	return scan.Located{}, errors.New("historical index required; no P2P txindex or RPC fallback")
}

func (s *Source) LocateBefore(ctx context.Context, id chainhash.Hash, height int64, _ uint32) (scan.Located, error) {
	if s.history == nil {
		return scan.Located{}, errors.New("history not initialized")
	}
	return s.history.LocateBefore(ctx, id, height)
}

// WaitHeight is transport readiness, never naxa acceptance or scan coverage.
func (s *Source) WaitHeight(ctx context.Context, height int64) error {
	if height < 0 || height > int64(^uint32(0)) {
		return errors.New("invalid ready height")
	}
	for {
		r, err := s.call(ctx, request{Op: "status"})
		if err != nil {
			return err
		}
		if int64(r.Headers) >= height && int64(r.Filters) >= height {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}
