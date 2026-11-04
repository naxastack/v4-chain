// Package admission prepares local BTC bindings outside consensus callbacks.
package admission

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/admission"
)

type Source interface {
	Status(context.Context) (p2psource.Status, error)
	Hash(context.Context, int64) (chainhash.Hash, error)
	Block(context.Context, chainhash.Hash) ([]byte, error)
}

var ErrQueueFull = errors.New("local admission queue full")

// Coordinator has no worker of its own. Runtime calls Refresh serially with its
// existing Source; proposal callbacks only Load, never Warm or Refresh.
type Coordinator struct {
	mu              sync.Mutex
	publication     *core.Publication
	view            core.AcceptedView
	demands         []core.Need
	sequence        uint64
	cache           []core.Binding
	cacheGeneration uint64
}

func New(enabled bool) *Coordinator                           { return &Coordinator{publication: core.NewPublication(enabled)} }
func (c *Coordinator) Load() (*core.Snapshot, core.Lifecycle) { return c.publication.Load() }
func (c *Coordinator) Start()                                 { c.publication.Start() }
func (c *Coordinator) Invalidate()                            { c.publication.Invalidate() }
func (c *Coordinator) Close()                                 { c.publication.Close() }

// Warm is bounded, copied and generation-invalidating on any accepted-view change.
func (c *Coordinator) Warm(view core.AcceptedView, needs []core.Need) error {
	if len(needs) > 128 {
		return ErrQueueFull
	}
	if len(view.ChainID) > 128 || view.TipHeight > 4096 {
		return errors.New("unsupported local admission view")
	}
	for _, n := range needs {
		if n.Size < 10 || n.Size > 100*1024 || n.Ref.Genesis != view.Genesis {
			return errors.New("invalid admission demand")
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	combined := make([]core.Need, 0, 128)
	if c.view == view {
		combined = append(combined, c.demands...)
	}
	seen := make(map[core.Ref]core.Need, len(combined))
	for _, n := range combined {
		seen[n.Ref] = n
	}
	for _, n := range needs {
		if old, ok := seen[n.Ref]; ok {
			if old != n {
				return errors.New("conflicting admission demand")
			}
			continue
		}
		if len(combined) == 128 {
			return ErrQueueFull
		}
		seen[n.Ref] = n
		combined = append(combined, n)
	}
	if c.view != view {
		c.publication.Invalidate()
		c.cache = nil
	}
	c.view = view
	c.demands = combined
	return nil
}
func (c *Coordinator) Refresh(ctx context.Context, source Source) error {
	c.mu.Lock()
	view := c.view
	needs := append([]core.Need(nil), c.demands...)
	c.mu.Unlock()
	_, life := c.publication.Load()
	if !life.Running || life.Closed {
		return errors.New("admission not running")
	}
	fail := func(err error) error { c.publication.Invalidate(); return err }
	before, err := source.Status(ctx)
	if err != nil {
		return fail(err)
	}
	if !before.Ready || core.Hash(before.Genesis) != view.Genesis {
		return fail(errors.New("local source not ready"))
	}
	hash, err := source.Hash(ctx, int64(view.TipHeight))
	if err != nil {
		return fail(err)
	}
	if core.Hash(hash) != view.TipHash {
		return fail(errors.New("local accepted tip mismatch"))
	}
	groups := make(map[core.Hash][]core.Need)
	order := make([]core.Hash, 0, 8)
	for _, n := range needs {
		if _, ok := groups[n.Ref.Block]; !ok {
			if len(order) == 8 {
				continue
			}
			order = append(order, n.Ref.Block)
		}
		groups[n.Ref.Block] = append(groups[n.Ref.Block], n)
	}
	var bindings []core.Binding
	rejected := make(map[core.Ref]bool)
	for _, h := range order {
		raw, e := source.Block(ctx, chainhash.Hash(h))
		if e != nil {
			return fail(e)
		}
		bs, bad, e := core.BindCompleteBlockPartial(raw, h, groups[h])
		if e != nil {
			return fail(e)
		}
		bindings = append(bindings, bs...)
		for _, ref := range bad {
			rejected[ref] = true
		}
	}
	after, err := source.Status(ctx)
	if err != nil {
		return fail(err)
	}
	hash, err = source.Hash(ctx, int64(view.TipHeight))
	if err != nil {
		return fail(err)
	}
	if !after.Ready || after.Genesis != before.Genesis || core.Hash(hash) != view.TipHash {
		return fail(errors.New("source changed while binding"))
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if ctx.Err() != nil {
		return fail(ctx.Err())
	}
	if c.view != view {
		return errors.New("accepted view changed")
	}
	if c.cacheGeneration != life.Generation {
		c.cache = nil
		c.cacheGeneration = life.Generation
	}
	// Background writes maintain recency; consensus reads never mutate this LRU.
	for _, b := range bindings {
		for i, old := range c.cache {
			if old.Ref == b.Ref {
				c.cache = append(c.cache[:i], c.cache[i+1:]...)
				break
			}
		}
		c.cache = append(c.cache, b)
		if len(c.cache) > 4096 {
			c.cache = c.cache[1:]
		}
	}
	pending := c.demands[:0]
	for _, n := range c.demands {
		done := rejected[n.Ref]
		for _, b := range bindings {
			if b.Need == n {
				done = true
				break
			}
		}
		if !done {
			pending = append(pending, n)
		}
	}
	c.demands = pending
	c.sequence++
	s, err := core.NewSnapshot(c.sequence, life.Generation, view, time.Now(), c.cache)
	if err != nil {
		return fail(err)
	}
	if !c.publication.Publish(s) {
		return errors.New("admission generation changed")
	}
	return nil
}
