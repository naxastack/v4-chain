package tss

import (
	"context"
	"errors"
	core "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/authorization"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/service"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"path/filepath"
	"sync"
	"time"
)

type Snapshot struct {
	Phase        string
	Discovered   uint64
	Error        bool
	SigningPhase string
}
type Runtime struct {
	mu              sync.Mutex
	config          Config
	state           *StateClient
	discovery       *Discovery
	execution       *store.Journal
	service         *service.Service
	snapshot        Snapshot
	observe         func(Snapshot)
	cancel          context.CancelFunc
	done            chan struct{}
	started, closed bool
	scan            int
	reconciled      activationCache
	signing         *SigningRunner
	signAfter       [32]byte
	lastSigning     *signingJob // one public job; never private SDK state
}

func New(c Config, observe func(Snapshot)) (*Runtime, error) {
	r := &Runtime{config: c, observe: observe, done: make(chan struct{}), snapshot: Snapshot{Phase: "disabled"}}
	if !c.Enabled {
		return r, nil
	}
	if c.SigningEnabled && c.GenesisID == ([32]byte{}) {
		return nil, core.ErrConfig
	}
	if _, e := store.LoadIdentity(c.Home); e != nil {
		return nil, e
	}
	for _, name := range []string{"discovery", "execution"} {
		h, e := store.OpenHome(filepath.Join(c.Home, name), true)
		if e != nil {
			return nil, e
		}
		if e = h.Close(); e != nil {
			return nil, e
		}
	}
	state, e := NewStateClient(c.API)
	if e != nil {
		return nil, e
	}
	r.state = state
	discovery, e := OpenDiscovery(filepath.Join(c.Home, "discovery"))
	if e != nil {
		state.Close()
		return nil, e
	}
	r.discovery = discovery
	execution, e := store.OpenJournal(filepath.Join(c.Home, "execution"), manifest.DefaultLimits())
	if e != nil {
		discovery.Close()
		state.Close()
		return nil, e
	}
	r.execution = execution
	runner := &ProtocolRunner{Config: c, State: state}
	durable, e := service.NewDurableRunner(execution, runner)
	if e != nil {
		execution.Close()
		discovery.Close()
		state.Close()
		return nil, e
	}
	if c.SigningEnabled {
		r.signing = &SigningRunner{Config: c}
		r.signing.watermark, e = authorization.OpenWatermark(c.Home, c.ChainID, c.GenesisID)
		if e != nil {
			execution.Close()
			discovery.Close()
			state.Close()
			return nil, e
		}
		signDurable, err := service.NewSigningDurableRunner(execution, r.signing)
		if err != nil {
			r.signing.watermark.Close()
			execution.Close()
			discovery.Close()
			state.Close()
			return nil, err
		}
		r.service, e = service.NewWithSigning(runner, durable, r.signing, signDurable)
	} else {
		r.service, e = service.New(runner, durable)
	}
	if e != nil {
		if r.signing != nil && r.signing.watermark != nil {
			r.signing.watermark.Close()
		}
		execution.Close()
		discovery.Close()
		state.Close()
		return nil, e
	}
	r.snapshot = Snapshot{Phase: "ready", Discovered: discovery.Cursor()}
	return r, nil
}
func (r *Runtime) Snapshot() Snapshot { r.mu.Lock(); defer r.mu.Unlock(); return r.snapshot }
func (r *Runtime) publish(phase string, err error) {
	if err == nil && phase != "closed" && r.service != nil && r.service.Failed() {
		phase = "execution_failed"
		err = core.ErrProtocol
	}
	r.mu.Lock()
	r.snapshot.Phase = phase
	r.snapshot.Error = err != nil
	if errors.Is(err, ErrLocalRecoveryRequired) {
		phase = "recovery_required"
		r.snapshot.Phase = phase
	}
	if r.discovery != nil {
		r.snapshot.Discovered = r.discovery.Cursor()
	}
	v := r.snapshot
	r.mu.Unlock()
	if r.observe != nil {
		r.observe(v)
	}
}
func (r *Runtime) Start(parent context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.started || (r.signing != nil && r.signing.State == nil) {
		return core.ErrConflict
	}
	if !r.config.Enabled {
		return nil
	}
	ctx, cancel := context.WithCancel(parent)
	r.cancel = cancel
	if e := r.service.Start(ctx); e != nil {
		cancel()
		return e
	}
	r.started = true
	go func() {
		defer close(r.done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			e := r.poll(ctx)
			r.publish("observing", e)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	return nil
}
func (r *Runtime) poll(ctx context.Context) error {
	// The worker owns the private store until its deferred close has finished.
	// Its activation gate queries committed state independently. Historical
	// reconciliation must not race that store owner between successive epochs.
	if r.service.Busy() {
		return nil
	}
	var height int64
	for page := 0; page < 4; page++ {
		after := r.discovery.Cursor()
		out, e := r.state.State(ctx, after, nil, height)
		if e != nil {
			return e
		}
		height = out.Height
		for _, task := range out.Tasks {
			if e = r.discovery.Append(task); e != nil {
				return e
			}
		}
		if out.NextSequence == 0 || out.NextSequence >= out.LastSequence {
			break
		}
	}
	tasks, e := r.discovery.Tasks()
	if e != nil {
		return e
	}
	if len(tasks) == 0 {
		return r.pollSigning(ctx)
	}
	for n := 0; n < 32 && n < len(tasks); n++ {
		i := r.scan % len(tasks)
		r.scan++
		task := tasks[i]
		var id [32]byte
		copy(id[:], task.TaskId)
		record, found, e := r.execution.FindSession(id)
		if e != nil {
			return e
		}
		if found {
			// An Active journal record belongs to the ceremony running in this
			// process. Any other status means that ceremony already started and
			// must not be submitted again; a committed certificate may still
			// need to activate the share already stored locally.
			if record.Status != store.Active {
				live, e := r.state.State(ctx, 0, task.TaskId, 0)
				if e != nil {
					return e
				}
				if len(live.Tasks) == 1 {
					if e = r.reconciled.reconcile(r.config.Home, live.Tasks[0], activateLocalShare); e != nil {
						return e
					}
					if live.Tasks[0].Status == "Active" {
						r.service.AcknowledgeRecovery(id)
					}
				}
			}
			continue
		}
		live, e := r.state.State(ctx, 0, task.TaskId, 0)
		if e != nil {
			return e
		}
		if len(live.Tasks) != 1 {
			return core.ErrProtocol
		}
		task = live.Tasks[0]
		if task.Status != "Authorized" {
			continue
		}
		m, e := manifest.Decode(task.Manifest)
		if e != nil {
			return e
		}
		if _, ok := m.Slot(r.config.Node); !ok {
			continue
		}
		raw, e := task.Marshal()
		if e != nil {
			return e
		}
		if e = r.service.Submit(ctx, service.Request{ID: id, Operation: m.Operation, Payload: raw}); e == nil {
			// Ownership transfers immediately, including within this poll batch.
			// A rotated cursor may otherwise visit an older activation next.
			return nil
		} else if !errors.Is(e, core.ErrReplay) && !errors.Is(e, core.ErrResource) {
			return e
		}
	}
	return r.pollSigning(ctx)
}
func (r *Runtime) Close() error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	started := r.started
	if r.cancel != nil {
		r.cancel()
	}
	r.mu.Unlock()
	if started {
		<-r.done
	}
	var err error
	if r.service != nil {
		err = errors.Join(err, r.service.Close())
	}
	if r.signing != nil && r.signing.watermark != nil {
		err = errors.Join(err, r.signing.watermark.Close())
	}
	if r.execution != nil {
		err = errors.Join(err, r.execution.Close())
	}
	if r.discovery != nil {
		err = errors.Join(err, r.discovery.Close())
	}
	if r.state != nil {
		r.state.Close()
	}
	r.publish("closed", err)
	return err
}
