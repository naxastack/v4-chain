package bitcoinregtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

type RegtestOptions struct {
	StateDir, CoreBin string
	RPCPort           int
}

func canonicalOwnedDir(path string, empty bool) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return ErrRegtestConfig
	}
	resolved, e := filepath.EvalSymlinks(path)
	if e != nil || resolved != path {
		return ErrRegtestConfig
	}
	st, e := os.Stat(path)
	if e != nil || !st.IsDir() {
		return ErrRegtestConfig
	}
	owner, ok := st.Sys().(*syscall.Stat_t)
	if !ok || int(owner.Uid) != os.Geteuid() {
		return ErrRegtestConfig
	}
	if empty {
		entries, e := os.ReadDir(path)
		if e != nil || len(entries) != 0 || st.Mode().Perm()&0077 != 0 {
			return ErrRegtestConfig
		}
	}
	return nil
}
func validateRegtestOptions(o RegtestOptions) error {
	if o.RPCPort < 1024 || o.RPCPort > 65535 || canonicalOwnedDir(o.StateDir, true) != nil || canonicalOwnedDir(o.CoreBin, false) != nil {
		return ErrRegtestConfig
	}
	for _, name := range []string{"bitcoind", "bitcoin-cli"} {
		p := filepath.Join(o.CoreBin, name)
		s, e := os.Lstat(p)
		if e != nil || !s.Mode().IsRegular() || s.Mode().Perm()&0111 == 0 {
			return ErrRegtestConfig
		}
	}
	l, e := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(o.RPCPort))
	if e != nil {
		return ErrRegtestConfig
	}
	return l.Close()
}

type ownedCore struct {
	client   CLIClient
	cmd      *exec.Cmd
	done     chan struct{}
	waitErr  error
	once     sync.Once
	closeErr error
	runID    string
}

func startCore(ctx context.Context, o RegtestOptions) (*ownedCore, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if e := validateRegtestOptions(o); e != nil {
		return nil, e
	}
	var token [16]byte
	if _, e := rand.Read(token[:]); e != nil {
		return nil, ErrRegtestConfig
	}
	id := hex.EncodeToString(token[:])
	marker, e := os.OpenFile(filepath.Join(o.StateDir, "naxa-tss-owned"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return nil, ErrRegtestConfig
	}
	_, e = marker.WriteString(id + "\n")
	ce := marker.Close()
	if e != nil || ce != nil {
		return nil, ErrRegtestConfig
	}
	cmd := exec.Command(filepath.Join(o.CoreBin, "bitcoind"), "-regtest", "-datadir="+o.StateDir, "-server=1", "-daemon=0", "-listen=0", "-connect=0", "-dnsseed=0", "-rpcbind=127.0.0.1", "-rpcallowip=127.0.0.1", "-rpcport="+strconv.Itoa(o.RPCPort), "-fallbackfee=0.00002000", "-txindex=1", "-printtoconsole=0", "-debuglogfile=0", "-persistmempool=0")
	// No pipes or raw startup logs retained: messages may contain local credentials.
	cmd.Stdout = nil
	cmd.Stderr = nil
	p := &ownedCore{client: CLIClient{Binary: filepath.Join(o.CoreBin, "bitcoin-cli"), StateDir: o.StateDir, Port: o.RPCPort}, cmd: cmd, done: make(chan struct{}), runID: id}
	if cmd.Start() != nil {
		return nil, ErrCoreRPC
	}
	go func() { p.waitErr = cmd.Wait(); close(p.done) }()
	ready, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		var info struct {
			Chain string `json:"chain"`
		}
		probe, stop := context.WithTimeout(ready, time.Second)
		err := p.client.Call(probe, "getblockchaininfo", nil, &info)
		stop()
		if err == nil && info.Chain == "regtest" {
			return p, nil
		}
		select {
		case <-p.done:
			return nil, ErrCoreRPC
		case <-ready.Done():
			if e := p.Close(); e != nil {
				return nil, e
			}
			return nil, ready.Err()
		case <-tick.C:
		}
	}
}
func (p *ownedCore) Close() error {
	p.once.Do(func() {
		select {
		case <-p.done:
			if p.waitErr != nil {
				p.closeErr = ErrRegtestCleanup
			}
			return
		default:
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		// Cancellation may arrive before cookie/RPC readiness. Retry stop only for
		// this owned child until ready; a single early failure must not abandon it.
		stopped := false
		for !stopped && ctx.Err() == nil {
			select {
			case <-p.done:
				if p.waitErr != nil {
					p.closeErr = ErrRegtestCleanup
				}
				return
			default:
			}
			probe, done := context.WithTimeout(ctx, time.Second)
			e := p.client.Call(probe, "stop", nil, nil)
			done()
			if e == nil {
				stopped = true
				break
			}
			select {
			case <-p.done:
				if p.waitErr != nil {
					p.closeErr = ErrRegtestCleanup
				}
				return
			case <-ctx.Done():
			case <-time.After(100 * time.Millisecond):
			}
		}
		select {
		case <-p.done:
			if p.waitErr != nil {
				p.closeErr = ErrRegtestCleanup
			}
		case <-ctx.Done():
			_ = p.cmd.Process.Kill()
			select {
			case <-p.done:
			case <-time.After(3 * time.Second):
			}
			p.closeErr = ErrRegtestCleanup
		}
	})
	return p.closeErr
}
func isCancellation(e error) bool {
	return errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded)
}
