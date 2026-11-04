// Package p2psource defines the in-process bitcoin-p2p-source boundary.
// It does not launch processes, manage private keys, match deposit addresses,
// or issue assets. A real P2P backend must pass cancellation and node dependency
// admission before it can be bound into dydxprotocold.
package p2psource

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
)

var ErrBusy = errors.New("bitcoin-p2p-source request already in flight")
var ErrClosed = errors.New("bitcoin-p2p-source closed")

// Backend owns its workers. Every read must honor cancellation; Close must stop
// and join all backend work, including active reads. Wrapping a blocking API in
// a detached goroutine does not satisfy this contract. Start receives the node
// lifetime context and must initialize without unbounded blocking.
type Backend interface {
	Start(context.Context) error
	Status(context.Context) (Status, error)
	Hash(context.Context, int64) (chainhash.Hash, error)
	Block(context.Context, chainhash.Hash) ([]byte, error)
	Close() error
}

// Status is local transport state, not naxa acceptance or qualified coverage.
type Status struct {
	Genesis          chainhash.Hash
	Headers, Filters uint32
	// Ready is a conservative local P2P sample, not naxa health or coverage.
	Ready bool
}
type Limits struct {
	MaxBlockBytes  int
	RequestTimeout time.Duration
}

func DefaultLimits() Limits {
	return Limits{MaxBlockBytes: 4_000_000, RequestTimeout: 30 * time.Second}
}

type Source struct {
	backend   Backend
	limits    Limits
	lifetime  context.Context
	cancel    context.CancelFunc
	gate      chan struct{}
	mu        sync.Mutex
	closed    bool
	calls     sync.WaitGroup
	closeOnce sync.Once
	closeErr  error
	history   *history
}

func New(nodeCtx context.Context, backend Backend, limits Limits) (*Source, error) {
	if nodeCtx == nil || backend == nil || limits.MaxBlockBytes < 81 || limits.MaxBlockBytes > 4_000_000 || limits.RequestTimeout <= 0 || limits.RequestTimeout > 30*time.Second {
		return nil, errors.New("invalid in-process source configuration")
	}
	if err := nodeCtx.Err(); err != nil {
		return nil, err
	}
	lifetime, cancel := context.WithCancel(nodeCtx)
	if err := backend.Start(lifetime); err != nil {
		cancel()
		return nil, errors.Join(err, backend.Close())
	}
	s := &Source{backend: backend, limits: limits, lifetime: lifetime, cancel: cancel, gate: make(chan struct{}, 1)}
	s.history = newHistory(s)
	if _, err := s.Status(nodeCtx); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

// invoke runs synchronously: it cannot hide a hung backend behind a timeout.
// Backend cancellation responsiveness is a separate, mandatory admission test.
func (s *Source) invoke(ctx context.Context, read func(context.Context) error) error {
	if s.backend == nil || s.cancel == nil {
		return ErrClosed
	}
	select {
	case s.gate <- struct{}{}:
	default:
		return ErrBusy
	}
	defer func() { <-s.gate }()
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ErrClosed
	}
	if err := s.lifetime.Err(); err != nil {
		s.mu.Unlock()
		return err
	}
	s.calls.Add(1)
	s.mu.Unlock()
	defer s.calls.Done()
	ctx, cancel := context.WithTimeout(ctx, s.limits.RequestTimeout)
	defer cancel()
	stop := context.AfterFunc(s.lifetime, cancel)
	defer stop()
	if err := ctx.Err(); err != nil {
		return err
	}
	err := read(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// Close cancels node-local work, closes the backend and joins active calls.
// It never terminates dydxprotocold or another process. The node lifecycle must
// call Close and wait before replacing a component or releasing its storage.
func (s *Source) Close() error {
	if s.backend == nil || s.cancel == nil {
		return ErrClosed
	}
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.cancel()
		s.mu.Unlock()
		s.closeErr = s.backend.Close()
		s.calls.Wait()
	})
	return s.closeErr
}

func (s *Source) Status(ctx context.Context) (Status, error) {
	var value Status
	err := s.invoke(ctx, func(ctx context.Context) error { var err error; value, err = s.backend.Status(ctx); return err })
	if err != nil {
		return Status{}, err
	}
	if value.Genesis != *chaincfg.RegressionNetParams.GenesisHash {
		return Status{}, errors.New("unexpected Bitcoin network")
	}
	return value, nil
}
func (s *Source) Hash(ctx context.Context, height int64) (chainhash.Hash, error) {
	if height < 0 || height > int64(^uint32(0)) {
		return chainhash.Hash{}, errors.New("invalid Bitcoin height")
	}
	var hash chainhash.Hash
	err := s.invoke(ctx, func(ctx context.Context) error { var err error; hash, err = s.backend.Hash(ctx, height); return err })
	if err != nil {
		return chainhash.Hash{}, err
	}
	return hash, nil
}
func (s *Source) Block(ctx context.Context, hash chainhash.Hash) ([]byte, error) {
	var data []byte
	err := s.invoke(ctx, func(ctx context.Context) error {
		var err error
		data, err = s.backend.Block(ctx, hash)
		if err != nil {
			return err
		}
		if len(data) > s.limits.MaxBlockBytes {
			return errors.New("complete block budget")
		}
		if _, _, err := scan.InspectBlock(data, hash); err != nil {
			return err
		}
		data = bytes.Clone(data)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return data, nil
}
func (s *Source) Locate(context.Context, chainhash.Hash) (scan.Located, error) {
	return scan.Located{}, errors.New("spending context required")
}
func (s *Source) LocateBefore(ctx context.Context, id chainhash.Hash, height int64, _ uint32) (scan.Located, error) {
	if s.history == nil {
		return scan.Located{}, ErrClosed
	}
	return s.history.locate(ctx, id, height)
}
func (s *Source) WaitHeight(ctx context.Context, height int64) error {
	if height < 0 || height > int64(^uint32(0)) {
		return errors.New("invalid ready height")
	}
	for {
		status, err := s.Status(ctx)
		if err != nil {
			return err
		}
		if int64(status.Headers) >= height && int64(status.Filters) >= height {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.lifetime.Done():
			return s.lifetime.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}
