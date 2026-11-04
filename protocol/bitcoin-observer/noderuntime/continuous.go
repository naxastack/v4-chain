package noderuntime

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/certification"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/headerfeed"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/health"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/storagebudget"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

var errSourceRestartLimit = errors.New("bounded source restart allowance exhausted; operator restart required")

const maxSourceRestarts = 3

// This digest binds local storage configuration only. It is not a V encoding,
// snapshot ID, cryptographic state proof or authority to report for an account.
func observerStoreConfig(c Config, p registry.Page) store.Config {
	b, _ := json.Marshal(struct {
		Tag, Chain, Account string
		Genesis, Controls   []byte
		Anchor              registry.Point
	}{"observer-storage/v1", c.ChainID, c.Account, p.Snapshot.Genesis, p.Snapshot.ControlDigest, p.Anchor})
	return store.Config{Domain: sha256.Sum256(b), Limits: store.Limits{MaxRecords: 100000, MaxBytes: 512 << 20, MaxValueBytes: 8 << 20, MaxBatchBytes: 32 << 20, MaxBatchOps: 100000}}
}

func terminalTickError(e error) bool {
	return errors.Is(e, store.ErrBudget) || errors.Is(e, store.ErrCorrupt) || errors.Is(e, store.ErrUncertain) || errors.Is(e, store.ErrClosed) || errors.Is(e, safety.ErrRequired) || errors.Is(e, outbox.ErrState) || errors.Is(e, certification.ErrState) || errors.Is(e, health.ErrState) || errors.Is(e, headerfeed.ErrState) || errors.Is(e, storagebudget.ErrBudget) || errors.Is(e, p2psource.ErrClosed)
}

func (r *Runtime) continuous(ctx context.Context) (err error) {
	r.update(func(v *Snapshot) { v.Phase = "waiting_registry" })
	ready, cancel := context.WithTimeout(ctx, r.readyTimeout)
	var index *registry.Index
	for {
		index, err = r.load(ready)
		if err == nil {
			break
		}
		select {
		case <-ready.Done():
			cancel()
			return ready.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	cancel()
	if e := ctx.Err(); e != nil {
		return e
	}
	p, e := index.SnapshotPage()
	if e != nil {
		return e
	}
	// The backend admits the real kernel quota before the observer DB is opened.
	// Both directories are siblings beneath that same existing limited mount.
	s, e := r.open(ctx)
	if e != nil {
		return e
	}
	defer func() {
		e := s.Close()
		r.mu.Lock()
		r.closeErr = errors.Join(r.closeErr, e)
		r.mu.Unlock()
		err = errors.Join(err, e)
	}()
	db, e := r.openStore(p)
	if e != nil {
		return e
	}
	defer func() {
		e := db.Close()
		r.mu.Lock()
		r.closeErr = errors.Join(r.closeErr, e)
		r.mu.Unlock()
		err = errors.Join(err, e)
	}()
	d, e := newDriver(db, s, r.cfg.ChainID, r.cfg.Account)
	if e != nil {
		return e
	}
	ticker := time.NewTicker(r.pollInterval)
	defer ticker.Stop()
	first := true
	restarts := 0
	for {
		tick, stop := context.WithTimeout(ctx, 60*time.Second)
		if !first {
			index, e = r.load(tick)
		}
		first = false
		sourceAttempted := e == nil
		var result tickResult
		if e == nil {
			status, se := s.Status(tick)
			e = se
			if e == nil && status.Genesis != *chaincfg.RegressionNetParams.GenesisHash {
				e = store.ErrConfig
			}
			if e == nil {
				height := status.Headers
				if status.Filters < height {
					height = status.Filters
				}
				if height > 4096 {
					e = store.ErrBudget
				} else {
					hash, he := s.Hash(tick, int64(height))
					e = he
					if e == nil {
						result, e = d.step(tick, index, registry.Point{Height: height, Hash: hash[:]})
					}
				}
				r.update(func(v *Snapshot) { v.Headers = status.Headers; v.Filters = status.Filters })
			}
		}
		// Reuse the existing worker and Source serially, outside consensus.
		if r.admission != nil {
			if e == nil {
				admissionErr := r.admission.Refresh(tick, s)
				if errors.Is(admissionErr, context.DeadlineExceeded) || errors.Is(admissionErr, p2psource.ErrClosed) {
					e = admissionErr
				}
			} else {
				r.admission.Invalidate()
			}
		}
		if e == nil && r.transport != nil {
			// Exactly one account consumer; query-before-send and durable retry
			// remain owned by the outbox. No mock or default signer is installed.
			if sendErr := d.queue.ProcessOne(tick, r.transport); sendErr != nil && !errors.Is(sendErr, outbox.ErrEmpty) && !errors.Is(sendErr, outbox.ErrDeferred) && !errors.Is(sendErr, outbox.ErrObsolete) {
				r.update(func(v *Snapshot) { v.Error = sendErr.Error() })
			}
		}
		stop()
		if e != nil {
			r.update(func(v *Snapshot) {
				v.Phase = "waiting_current_state"
				v.Error = e.Error()
				v.HeartbeatReady = false
				v.HeartbeatQueued = false
			})
			if ctx.Err() != nil {
				return ctx.Err()
			}
			// The admitted backend intentionally stops its service when a read
			// deadline cancels. It cannot be retried in place. Join it before a
			// bounded replacement, preserving the DB and all business cursors.
			if sourceAttempted && errors.Is(e, context.DeadlineExceeded) {
				if restarts >= maxSourceRestarts {
					return errors.Join(errSourceRestartLimit, e)
				}
				if closeErr := s.Close(); closeErr != nil {
					r.mu.Lock()
					r.closeErr = errors.Join(r.closeErr, closeErr)
					r.mu.Unlock()
					return errors.Join(e, closeErr)
				}
				r.update(func(v *Snapshot) { v.Phase = "waiting_source_restart" })
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-ticker.C:
				}
				fresh, openErr := r.open(ctx)
				if openErr != nil {
					return openErr
				}
				s = fresh
				d.source = fresh
				restarts++
				r.update(func(v *Snapshot) { v.SourceRestarts = restarts })
				continue
			}
			if terminalTickError(e) || errors.Is(e, store.ErrConfig) {
				return e
			}
		} else {
			r.update(func(v *Snapshot) {
				v.Phase = result.Phase
				v.Error = ""
				v.RegistryHeight = index.Ref.Height
				v.RegistryVersion = index.Ref.Version
				v.IndexedNext = result.Next
				v.Height = int64(result.Next) - 1
				v.Hash = result.IndexedHash
				v.Covered = result.Covered
				v.Assembled = result.Assembled
				v.HeartbeatReady = result.HeartbeatReady
				v.HeartbeatQueued = result.HeartbeatQueued
				v.HeaderPublicationNext = result.HeaderPublicationNext
			})
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
