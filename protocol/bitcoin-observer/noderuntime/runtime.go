// Package noderuntime owns a bounded, read-only observation inside the node.
// It has no SDK, private-key or issuance dependency. Optional SDK transmission
// is an explicit host-supplied outbox port, not default signing authority.
package noderuntime

import (
	"context"
	"errors"
	"fmt"
	localadmission "github.com/dydxprotocol/v4-chain/bitcoin-observer/admission"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	coreadmission "github.com/dydxprotocol/v4-chain/protocol/bitcoin/admission"
	"net"
	"net/url"
	"strconv"
	"sync"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource/neutrinobackend"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/statemigration"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

type Config struct {
	Enabled                           bool
	ChainID, API, StateDir, QuotaRoot string
	Peers                             []string
	Height                            int64
	Account                           string
	RegistryLimits                    registry.RegistryLimits
}

func (c Config) Validate() error {
	if !c.Enabled {
		return nil
	}
	if c.ChainID == "" || len(c.ChainID) > 128 || c.Height < -1 || c.Height > 4096 || (c.Height == -1 && (c.Account == "" || len(c.Account) > 128)) {
		return errors.New("chain ID and regtest height 0..4096, or height -1 with observer account, required")
	}
	if c.RegistryLimits != (registry.RegistryLimits{}) {
		if err := c.RegistryLimits.Validate(); err != nil {
			return err
		}
		if c.RegistryLimits.MaxRows > 250000 || c.RegistryLimits.MaxBytes > 512<<20 {
			return store.ErrConfig
		}
	}
	u, err := url.Parse(c.API)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || !net.ParseIP(u.Hostname()).IsLoopback() {
		return errors.New("explicit numeric loopback node API required")
	}
	p, err := strconv.Atoi(u.Port())
	if err != nil || p < 1 || p > 65535 {
		return errors.New("explicit node API port required")
	}
	_, err = neutrinobackend.NewNeutrinoBackend(neutrinobackend.NeutrinoConfig{StateDir: c.StateDir, QuotaRoot: c.QuotaRoot, Peers: c.Peers})
	return err
}

// Snapshot is a copied diagnostic view, not authenticated coverage or credit.
type Snapshot struct {
	Phase                           string
	Running, Stopped                bool
	Error                           string
	Headers, Filters                uint32
	Height                          int64
	Hash                            string
	RegistryHeight, RegistryVersion uint64
	RegistryFormat                  uint32
	RegistryRevision                uint64
	Events, Evidence, Matched       int
	IndexedNext                     uint32
	Covered, Assembled              bool
	// Local heartbeat readiness/work only, never chain health or qualification.
	HeartbeatReady, HeartbeatQueued bool
	SourceRestarts                  int
	HeaderPublicationNext           uint32
}

type source interface {
	scan.Source
	scan.ContextSource
	Status(context.Context) (p2psource.Status, error)
	WaitHeight(context.Context, int64) error
	Close() error
}

type Runtime struct {
	gateway         *registry.Gateway
	registryQuery   registryQueryV2
	addressCodec    func([]byte) (string, error)
	transport       outbox.Transport
	admission       *localadmission.Coordinator
	cfg             Config
	mu              sync.Mutex
	view            Snapshot
	started, closed bool
	cancel          context.CancelFunc
	done            chan struct{}
	notify          func(Snapshot)
	load            func(context.Context) (*registry.Index, error)
	open            func(context.Context) (source, error)
	readyTimeout    time.Duration
	closeQuery      func()
	closeErr        error
	pollInterval    time.Duration
	openStore       func(registry.Page) (*store.Store, error)
}

// New validates without opening storage, connecting to peers or querying state.
func New(c Config, notify func(Snapshot)) (*Runtime, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	c.Peers = append([]string(nil), c.Peers...)
	r := &Runtime{admission: localadmission.New(c.Enabled), cfg: c, notify: notify, readyTimeout: 120 * time.Second, pollInterval: time.Second, view: Snapshot{Phase: "disabled", Height: c.Height}}
	r.openStore = func(p registry.Page) (*store.Store, error) {
		cfg := observerStoreConfig(c, p)
		path, expected, e := resolveObserverDBPath(c, c.StateDir+"-observer", cfg)
		if e != nil {
			return nil, e
		}
		db, e := store.Open(path, cfg)
		if p.V2 != nil && errors.Is(e, store.ErrConfig) {
			return nil, fmt.Errorf("%w: %v", ErrRegistryMigrationRequired, e)
		}
		if e == nil {
			if ready := statemigration.EnsureOperational(db, expected); ready != nil {
				return nil, errors.Join(ready, db.Close())
			}
		}
		return db, e
	}
	if !c.Enabled {
		return r, nil
	}
	g, err := registry.NewGateway(c.API)
	if err != nil {
		return nil, err
	}
	r.view.Phase = "prepared"
	r.closeQuery = g.Close
	r.gateway = g
	r.load = func(ctx context.Context) (*registry.Index, error) { return registry.Load(ctx, g, c.ChainID) }
	r.open = func(ctx context.Context) (source, error) {
		b, err := neutrinobackend.NewNeutrinoBackend(neutrinobackend.NeutrinoConfig{StateDir: c.StateDir, QuotaRoot: c.QuotaRoot, Peers: c.Peers})
		if err != nil {
			return nil, err
		}
		return p2psource.New(ctx, b, p2psource.DefaultLimits())
	}
	return r, nil
}

func (r *Runtime) Snapshot() Snapshot { r.mu.Lock(); defer r.mu.Unlock(); return r.view }

// SetSubmissionTransport is explicit host injection before Start. It never
// discovers a wallet, creates a key, or enables a default sender.
func (r *Runtime) SetSubmissionTransport(t outbox.Transport) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.started || r.closed || t == nil {
		return errors.New("submission transport must be installed before start")
	}
	r.transport = t
	return nil
}

// WarmAdmission runs outside proposal and Finalize callbacks.
func (r *Runtime) WarmAdmission(view coreadmission.AcceptedView, needs []coreadmission.Need) error {
	if r.admission == nil {
		return errors.New("admission unavailable")
	}
	return r.admission.Warm(view, needs)
}
func (r *Runtime) LoadAdmissionSnapshot() (*coreadmission.Snapshot, coreadmission.Lifecycle) {
	if r.admission == nil {
		return nil, coreadmission.Lifecycle{}
	}
	return r.admission.Load()
}

// Start is idempotent; a closed instance can never be restarted.
func (r *Runtime) Start(parent context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if parent == nil {
		return errors.New("node context required")
	}
	if r.closed {
		return p2psource.ErrClosed
	}
	if err := parent.Err(); err != nil {
		return err
	}
	if !r.cfg.Enabled || r.started {
		return nil
	}
	r.started = true
	if r.admission != nil {
		r.admission.Start()
	}
	ctx, cancel := context.WithCancel(parent)
	r.cancel, r.done = cancel, make(chan struct{})
	r.view.Running = true
	go r.run(ctx)
	return nil
}

// Close joins the actual worker and backend, without a detached timeout waiter.
func (r *Runtime) Close() error {
	if r.admission != nil {
		r.admission.Close()
	}
	r.mu.Lock()
	r.closed = true
	cancel, done := r.cancel, r.done
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
	r.mu.Lock()
	r.view.Stopped = true
	err := r.closeErr
	r.mu.Unlock()
	return err
}

func (r *Runtime) update(f func(*Snapshot)) {
	r.mu.Lock()
	f(&r.view)
	v := r.view
	r.mu.Unlock()
	if r.notify != nil {
		r.notify(v)
	}
}

func (r *Runtime) observe(ctx context.Context) (result *scan.Result, err error) {
	r.update(func(v *Snapshot) { v.Phase = "waiting_registry" })
	if r.registryQuery != nil {
		probe, stop := context.WithTimeout(ctx, r.readyTimeout)
		configured, e := r.registryQuery.ConfiguredV2(probe)
		stop()
		if e != nil {
			return nil, e
		}
		if configured {
			return nil, errors.New("v2 registry requires durable continuous observation, not the legacy single-block diagnostic")
		}
	}
	ready, cancel := context.WithTimeout(ctx, r.readyTimeout)
	defer cancel()
	var index *registry.Index
	for {
		index, err = r.load(ready)
		if err == nil {
			break
		}
		select {
		case <-ready.Done():
			return nil, fmt.Errorf("registry not ready: %w", ready.Err())
		case <-time.After(250 * time.Millisecond):
		}
	}
	if err := ready.Err(); err != nil {
		return nil, err
	}
	r.update(func(v *Snapshot) {
		v.Phase = "syncing"
		v.RegistryHeight = index.Ref.Height
		v.RegistryVersion = index.Ref.Version
	})
	s, err := r.open(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		closeErr := s.Close()
		r.mu.Lock()
		r.closeErr = closeErr
		r.mu.Unlock()
		err = errors.Join(err, closeErr)
	}()
	if err = s.WaitHeight(ready, r.cfg.Height); err != nil {
		return nil, err
	}
	status, err := s.Status(ctx)
	if err != nil {
		return nil, err
	}
	r.update(func(v *Snapshot) { v.Phase = "scanning"; v.Headers = status.Headers; v.Filters = status.Filters })
	// Bound the complete scan, including all historical prevout reads.
	readCtx, stop := context.WithTimeout(ctx, 120*time.Second)
	defer stop()
	var previous *chainhash.Hash
	if r.cfg.Height > 0 {
		p, e := s.Hash(readCtx, r.cfg.Height-1)
		if e != nil {
			return nil, e
		}
		previous = &p
	}
	return scan.Read(readCtx, s, index, scan.DefaultConfig(), r.cfg.Height, previous)
}

func (r *Runtime) run(ctx context.Context) {
	if r.admission != nil {
		defer r.admission.Invalidate()
	}
	defer close(r.done)
	if r.closeQuery != nil {
		defer r.closeQuery()
	}
	if r.cfg.Height == -1 {
		err := r.continuous(ctx)
		r.update(func(v *Snapshot) {
			v.Running = false
			v.HeartbeatReady = false
			v.HeartbeatQueued = false
			v.Phase = "failed"
			if err != nil {
				v.Error = err.Error()
			}
			if ctx.Err() != nil {
				v.Phase = "stopped"
			}
		})
		return
	}
	result, err := r.observe(ctx)
	r.update(func(v *Snapshot) {
		v.Running = false
		if err != nil {
			v.Phase = "failed"
			v.Error = err.Error()
			if ctx.Err() != nil {
				v.Phase = "stopped"
			}
			return
		}
		v.Phase = "observed"
		v.Hash = result.Hash.String()
		v.Events = len(result.Events)
		v.Evidence = len(result.Evidence)
		for _, e := range result.Events {
			if e.RegistrationID != 0 {
				v.Matched++
			}
		}
	})
}
