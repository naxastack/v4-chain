// Package neutrinobackend binds the controlled Neutrino library to the
// in-process source contract. It is regtest-only and never starts a process.
package neutrinobackend

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/btcsuite/btcwallet/walletdb"
	_ "github.com/btcsuite/btcwallet/walletdb/bdb"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/storagebudget"
	"github.com/lightninglabs/neutrino"
)

type Status = p2psource.Status

var ErrBusy = p2psource.ErrBusy
var ErrClosed = p2psource.ErrClosed

// NeutrinoConfig is an explicit, regtest-only admission configuration. It is
// not a node deployment default. The backend never changes Neutrino globals.
// Read/write budgets cover the entire instance, not just one TCP connection.
type NeutrinoConfig struct {
	StateDir string
	// QuotaRoot must already reside on a kernel-limited filesystem <=1 GiB.
	// StateDir must be its immediate child. No mount or privilege is acquired.
	QuotaRoot string
	Peers     []string
}

// Only one service is admitted per process until Close has joined its work and
// released its DB. This also prevents unsafe use of upstream package globals.
var neutrinoOwner atomic.Bool

type NeutrinoBackend struct {
	cfg                      NeutrinoConfig
	mu                       sync.Mutex
	started, closed, stopped bool
	life                     context.Context
	cancel                   context.CancelFunc
	svc                      *neutrino.ChainService
	db                       walletdb.DB
	calls                    sync.WaitGroup
	stopOnce, closeOnce      sync.Once
	stopErr, closeErr        error
	watchDone                chan struct{}
	owner                    bool
	fault                    error
	netMu                    sync.Mutex
	connections              map[*budgetConn]struct{}
	dials                    int
	dialWait                 sync.WaitGroup
	readLeft, writeLeft      int64
}

var _ p2psource.Backend = (*NeutrinoBackend)(nil)

func NewNeutrinoBackend(cfg NeutrinoConfig) (*NeutrinoBackend, error) {
	if !filepath.IsAbs(cfg.StateDir) || !filepath.IsAbs(cfg.QuotaRoot) || filepath.Dir(cfg.StateDir) != cfg.QuotaRoot || len(cfg.Peers) < 1 || len(cfg.Peers) > 2 {
		return nil, errors.New("absolute state directory and one or two explicit regtest peers required")
	}
	seen := make(map[string]bool)
	for _, address := range cfg.Peers {
		host, port, err := net.SplitHostPort(address)
		n, e := strconv.Atoi(port)
		if err != nil || e != nil || n < 1 || n > 65535 || !net.ParseIP(host).IsLoopback() || seen[address] {
			return nil, errors.New("distinct numeric loopback peers required")
		}
		seen[address] = true
	}
	cfg.Peers = append([]string(nil), cfg.Peers...)
	return &NeutrinoBackend{cfg: cfg, connections: make(map[*budgetConn]struct{}), readLeft: 8 << 20, writeLeft: 2 << 20}, nil
}

func (b *NeutrinoBackend) Start(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ctx == nil || b.started || b.closed {
		return errors.New("invalid backend lifetime")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := storagebudget.Check(b.cfg.QuotaRoot, 1<<30, 16<<20); err != nil {
		return err
	}
	if !neutrinoOwner.CompareAndSwap(false, true) {
		return ErrBusy
	}
	b.owner = true
	failed := true
	defer func() {
		if failed {
			if b.svc != nil {
				_ = b.svc.CloseHeaderStores()
			}
			if b.db != nil {
				_ = b.db.Close()
			}
			if b.cancel != nil {
				b.cancel()
			}
			b.owner = false
			neutrinoOwner.Store(false)
		}
	}()
	if err := os.MkdirAll(b.cfg.StateDir, 0700); err != nil {
		return err
	}
	// Reused state must be small and contain only ordinary files/directories.
	// This is an admission check, NOT a hard runtime filesystem quota.
	var total int64
	if err := filepath.WalkDir(b.cfg.StateDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("symlink state refused")
		}
		if !d.IsDir() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() {
				return errors.New("nonregular state refused")
			}
			total += info.Size()
			if total > 32<<20 {
				return errors.New("state admission budget exceeded")
			}
		}
		return nil
	}); err != nil {
		return err
	}
	// Inspect an existing cache before opening/mutating its database. Transport
	// parameters alone do not prove that reused files belong to this network.
	genesisFile, err := os.Open(filepath.Join(b.cfg.StateDir, "block_headers.bin"))
	if err == nil {
		var header wire.BlockHeader
		decodeErr := header.Deserialize(io.LimitReader(genesisFile, 80))
		closeErr := genesisFile.Close()
		if decodeErr != nil || closeErr != nil || header.BlockHash() != *chaincfg.RegressionNetParams.GenesisHash {
			return errors.Join(errors.New("invalid or wrong-network header cache"), decodeErr, closeErr)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	b.life, b.cancel = context.WithCancel(ctx)
	path := filepath.Join(b.cfg.StateDir, "filters.db")
	err = nil
	if _, e := os.Stat(path); errors.Is(e, os.ErrNotExist) {
		b.db, err = walletdb.Create("bdb", path, true, time.Second)
	} else {
		b.db, err = walletdb.Open("bdb", path, true, time.Second)
	}
	if err != nil {
		return err
	}
	b.svc, err = neutrino.NewChainService(neutrino.Config{
		DataDir: b.cfg.StateDir, Database: b.db, ChainParams: chaincfg.RegressionNetParams,
		ConnectPeers: b.cfg.Peers, BlockCacheSize: 16 << 20, FilterCacheSize: 8 << 20,
		NameResolver: numericLoopbackOnly,
		Dialer:       b.dial,
	})
	if err != nil {
		return err
	}
	if err = b.svc.Start(b.life); err != nil {
		_ = b.svc.Stop()
		return err
	}
	b.started = true
	b.watchDone = make(chan struct{})
	go func() {
		defer close(b.watchDone)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-b.life.Done():
				b.stopTransport()
				return
			case <-ticker.C:
				if err := storagebudget.Check(b.cfg.QuotaRoot, 1<<30, 16<<20); err != nil {
					b.mu.Lock()
					b.fault = err
					b.mu.Unlock()
					b.stopTransport()
					return
				}
			}
		}
	}()
	failed = false
	return nil
}

// Upstream also sends explicit host:port addresses through this hook. Permit
// only literal loopback IPs; rejecting all lookups would reject configured peers.
func numericLoopbackOnly(address string) ([]net.IP, error) {
	host := address
	if h, _, err := net.SplitHostPort(address); err == nil {
		host = h
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return nil, errors.New("DNS/discovery disabled")
	}
	return []net.IP{ip}, nil
}

// stopTransport joins upstream network/work-manager shutdown. It never waits
// for our active caller (which may itself be waiting for this shutdown).
func (b *NeutrinoBackend) stopTransport() {
	b.stopOnce.Do(func() {
		b.mu.Lock()
		b.stopped = true
		cancel, svc := b.cancel, b.svc
		b.mu.Unlock()
		if cancel != nil {
			cancel()
		}
		b.netMu.Lock()
		conns := make([]*budgetConn, 0, len(b.connections))
		for c := range b.connections {
			conns = append(conns, c)
		}
		b.netMu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
		if svc != nil {
			b.stopErr = svc.Stop()
		}
		b.dialWait.Wait()
	})
}

func (b *NeutrinoBackend) Close() error {
	b.closeOnce.Do(func() {
		b.mu.Lock()
		b.closed = true
		started := b.started
		b.mu.Unlock()
		if started {
			b.stopTransport()
			<-b.watchDone
			b.calls.Wait()
			b.closeErr = b.stopErr
			b.closeErr = errors.Join(b.closeErr, b.svc.CloseHeaderStores())
			b.closeErr = errors.Join(b.closeErr, b.db.Close())
		}
		if b.owner {
			b.owner = false
			neutrinoOwner.Store(false)
		}
	})
	return b.closeErr
}

// read is synchronous. The cancellation callback stops the WHOLE service and
// is joined before returning; no detached GetBlock goroutine is abandoned.
func (b *NeutrinoBackend) read(ctx context.Context, f func() error) error {
	if ctx == nil {
		return errors.New("nil read context")
	}
	b.mu.Lock()
	if !b.started || b.closed || b.stopped {
		fault := b.fault
		b.mu.Unlock()
		if fault != nil {
			return fault
		}
		return ErrClosed
	}
	if err := ctx.Err(); err != nil {
		b.mu.Unlock()
		return err
	}
	b.calls.Add(1)
	b.mu.Unlock()
	defer b.calls.Done()
	if err := storagebudget.Check(b.cfg.QuotaRoot, 1<<30, 16<<20); err != nil {
		b.mu.Lock()
		b.fault = err
		b.mu.Unlock()
		b.stopTransport()
		return err
	}
	joined := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { defer close(joined); b.stopTransport() })
	err := f()
	if !stop() {
		<-joined
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (b *NeutrinoBackend) Status(ctx context.Context) (Status, error) {
	s := Status{Genesis: *chaincfg.RegressionNetParams.GenesisHash}
	err := b.read(ctx, func() error {
		_, h, e := b.svc.BlockHeaders.ChainTip()
		if e != nil {
			return e
		}
		s.Headers = h
		_, h, e = b.svc.RegFilterHeaders.ChainTip()
		s.Filters = h
		if e == nil {
			s.Ready = b.svc.NaxaSyncReady()
		}
		return e
	})
	return s, err
}
func (b *NeutrinoBackend) Hash(ctx context.Context, height int64) (chainhash.Hash, error) {
	var result chainhash.Hash
	if height < 0 || height > 4096 {
		return result, errors.New("regtest header horizon exceeded")
	}
	err := b.read(ctx, func() error {
		h, e := b.svc.GetBlockHash(height)
		if e == nil {
			result = *h
		}
		return e
	})
	return result, err
}
func (b *NeutrinoBackend) Block(ctx context.Context, h chainhash.Hash) ([]byte, error) {
	var result []byte
	err := b.read(ctx, func() error {
		block, e := b.svc.GetBlock(h)
		if e != nil {
			return e
		}
		if block.MsgBlock().SerializeSize() > 4_000_000 {
			return errors.New("complete block budget")
		}
		var raw bytes.Buffer
		if e = block.MsgBlock().Serialize(&raw); e != nil {
			return e
		}
		result = raw.Bytes()
		return nil
	})
	return result, err
}

func (b *NeutrinoBackend) dial(addr net.Addr) (net.Conn, error) {
	allowed := false
	for _, p := range b.cfg.Peers {
		allowed = allowed || p == addr.String()
	}
	if !allowed {
		return nil, errors.New("unconfigured peer refused")
	}
	b.netMu.Lock()
	if err := b.life.Err(); err != nil {
		b.netMu.Unlock()
		return nil, err
	}
	if b.dials+len(b.connections) >= 2 {
		b.netMu.Unlock()
		return nil, ErrBusy
	}
	b.dials++
	b.dialWait.Add(1)
	b.netMu.Unlock()
	defer b.dialWait.Done()
	c, err := (&net.Dialer{Timeout: time.Second}).DialContext(b.life, "tcp", addr.String())
	b.netMu.Lock()
	b.dials--
	if err != nil {
		b.netMu.Unlock()
		return nil, err
	}
	if b.life.Err() != nil {
		b.netMu.Unlock()
		c.Close()
		return nil, b.life.Err()
	}
	w := &budgetConn{Conn: c, owner: b}
	b.connections[w] = struct{}{}
	b.netMu.Unlock()
	return &guardedConn{Conn: w}, nil
}

type budgetConn struct {
	net.Conn
	owner *NeutrinoBackend
	once  sync.Once
	err   error
}

func (c *budgetConn) Close() error {
	c.once.Do(func() {
		c.err = c.Conn.Close()
		c.owner.netMu.Lock()
		delete(c.owner.connections, c)
		c.owner.netMu.Unlock()
	})
	return c.err
}
func (c *budgetConn) transfer(p []byte, write bool) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	b := c.owner
	b.netMu.Lock()
	left := &b.readLeft
	if write {
		left = &b.writeLeft
	}
	n := int64(len(p))
	if n > *left {
		n = *left
	}
	*left -= n
	b.netMu.Unlock()
	if n == 0 {
		b.cancel()
		return 0, fmt.Errorf("P2P lifetime byte budget: %w", io.ErrUnexpectedEOF)
	}
	var used int
	var err error
	if write {
		used, err = c.Conn.Write(p[:n])
	} else {
		used, err = c.Conn.Read(p[:n])
	}
	b.netMu.Lock()
	*left += n - int64(used)
	b.netMu.Unlock()
	return used, err
}
func (c *budgetConn) Read(p []byte) (int, error)  { return c.transfer(p, false) }
func (c *budgetConn) Write(p []byte) (int, error) { return c.transfer(p, true) }
