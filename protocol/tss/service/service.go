// Package service owns bounded in-process ceremony scheduling. It never grants
// chain authorization or implicitly activates a prepared result.
package service

import (
	"context"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"sync"
	"time"
)

type Request struct {
	ID        [32]byte
	Operation manifest.Operation
	Payload   []byte
}
type Verifier interface {
	Verify(context.Context, Request) error
}

// Runner must durably reserve the task before any protocol message is emitted.
// It returns public prepared results through its injected persistence adapter.
type Runner interface {
	Run(context.Context, Request) error
}
type queued struct {
	request Request
	expires time.Time
}
type Service struct {
	mu              sync.Mutex
	verifier        Verifier
	runner          Runner
	signingVerifier Verifier
	signingRunner   Runner
	queue           chan queued
	done            chan struct{}
	cancel          context.CancelFunc
	started, closed bool
	bytes           int
	pending         map[[32]byte]bool
	lastFailed      bool
	lastFailedID    [32]byte
}

func New(v Verifier, r Runner) (*Service, error) {
	if v == nil || r == nil {
		return nil, tss.ErrConfig
	}
	return &Service{verifier: v, runner: r, queue: make(chan queued, 8), done: make(chan struct{}), pending: make(map[[32]byte]bool)}, nil
}
func (s *Service) Start(parent context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started || s.closed || parent == nil {
		return tss.ErrConflict
	}
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel
	s.started = true
	go s.loop(ctx)
	return nil
}
func (s *Service) Submit(ctx context.Context, r Request) error {
	if r.Operation == manifest.Sign && (s.signingVerifier == nil || s.signingRunner == nil) {
		return tss.ErrOperationNotImplemented
	}
	if r.Operation != manifest.DKG && r.Operation != manifest.Refresh && r.Operation != manifest.Reshare && r.Operation != manifest.Sign {
		return tss.ErrConfig
	}
	if r.ID == ([32]byte{}) || len(r.Payload) == 0 || len(r.Payload) > 65536 {
		return tss.ErrConfig
	}
	r.Payload = append([]byte(nil), r.Payload...)
	if e := ctx.Err(); e != nil {
		return e
	}
	verifier := s.verifier
	if r.Operation == manifest.Sign {
		verifier = s.signingVerifier
	}
	if e := verifier.Verify(ctx, r); e != nil {
		return e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started || s.closed {
		return tss.ErrConflict
	}
	if s.pending[r.ID] {
		return tss.ErrReplay
	}
	if len(s.queue) >= 8 || s.bytes+len(r.Payload) > 512<<10 {
		return tss.ErrResource
	}
	s.pending[r.ID] = true
	s.bytes += len(r.Payload)
	s.queue <- queued{r, time.Now().Add(time.Minute)}
	return nil
}
func (s *Service) loop(ctx context.Context) {
	defer close(s.done)
	for {
		select {
		case <-ctx.Done():
			return
		case q := <-s.queue:
			s.mu.Lock()
			s.bytes -= len(q.request.Payload)
			s.mu.Unlock()
			timeout := time.Minute
			verifier, runner := s.verifier, s.runner
			if q.request.Operation == manifest.Sign {
				timeout = 20 * time.Minute
				verifier, runner = s.signingVerifier, s.signingRunner
			}
			child, cancel := context.WithTimeout(ctx, timeout)
			e := child.Err()
			if e == nil && !time.Now().Before(q.expires) {
				e = context.DeadlineExceeded
			}
			if e == nil {
				e = verifier.Verify(child, q.request)
			}
			if e == nil {
				e = runner.Run(child, q.request)
			}
			cancel()
			s.mu.Lock()
			delete(s.pending, q.request.ID)
			s.lastFailed = e != nil
			s.lastFailedID = q.request.ID
			s.mu.Unlock()
		}
	}
}

// Failed returns only a bounded diagnostic bit, never protocol errors or secrets.
func (s *Service) Failed() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.lastFailed }

// Busy includes the active runner and queued work. Reconciliation must not open
// the same private store while a ceremony owns it.
func (s *Service) Busy() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.pending) != 0 }

// AcknowledgeRecovery clears a diagnostic only after the caller verified the
// original task's committed certificate and successfully activated its share,
// or verified the matching signing job's committed complete payment signature.
// It neither changes durable session records nor authorizes another SDK run.
func (s *Service) AcknowledgeRecovery(id [32]byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastFailed && s.lastFailedID == id {
		s.lastFailed = false
	}
}

func (s *Service) Close() error {
	s.mu.Lock()
	s.closed = true
	started := s.started
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	if started {
		<-s.done
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.queue) > 0 {
		q := <-s.queue
		delete(s.pending, q.request.ID)
	}
	s.bytes = 0
	return nil
}

// NewWithSigning keeps the historical constructor closed to Sign. Hosts must
// explicitly inject both authorization and execution capabilities.
func NewWithSigning(v Verifier, r Runner, sv Verifier, sr Runner) (*Service, error) {
	if sv == nil || sr == nil {
		return nil, tss.ErrConfig
	}
	s, e := New(v, r)
	if e != nil {
		return nil, e
	}
	s.signingVerifier = sv
	s.signingRunner = sr
	return s, nil
}
