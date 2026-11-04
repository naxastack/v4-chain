// Package reorg atomically reconciles local history, address and candidate
// references with a verified P2P selection aligned to a fixed D11 snapshot.
// It does not roll back balances, erase issuance markers or clear chain disputes.
package reorg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/backfill"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/certification"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

var ErrNotAligned = errors.New("verified P2P selection and fixed D11 accepted tip are not aligned; wait")
var ErrChanged = errors.New("captured P2P selection changed; refresh without advancing")

type Coordinator struct {
	DB             *store.Store
	Source         history.Source
	Chain, Account string
	MaxDepth       uint32
	beforeCommit   func(*store.Tx) error
}
type Result struct {
	Changed       bool
	Next, Orphans uint32
}
type event struct {
	Before    uint64
	Next      uint32
	SourceTip registry.Point
	Orphaned  []chainhash.Hash
}

func (c *Coordinator) fence(revision uint64, page registry.Page, reason string) error {
	_, e := c.DB.Update(revision, func(tx *store.Tx) error {
		if e := backfill.StageUnknown(tx, page); e != nil {
			return e
		}
		return safety.Require(tx, reason, revision)
	})
	return errors.Join(safety.ErrRequired, e)
}

// Recover accepts a tip from the verified local P2P header adapter, never an
// advertised peer height or arbitrary RPC claim. The fixed D11 accepted point
// must also lie on that selection before any local business reference changes.
func (c *Coordinator) Recover(ctx context.Context, tip registry.Point) (Result, error) {
	var result Result
	if c.DB == nil || c.Source == nil || c.Chain == "" || c.Account == "" || c.MaxDepth == 0 || c.MaxDepth > history.MaxBlocks || tip.Height >= history.MaxBlocks || len(tip.Hash) != 32 {
		return result, store.ErrConfig
	}
	if e := ctx.Err(); e != nil {
		return result, e
	}
	var revision uint64
	var old []chainhash.Hash
	var page registry.Page
	e := c.DB.View(func(v store.View) error {
		if e := safety.Check(v); e != nil {
			return e
		}
		revision = v.Revision
		var e error
		old, e = history.Selected(v)
		if e != nil {
			return e
		}
		saved, e := registry.SnapshotFrom(v, c.Chain)
		page = saved.Page
		return e
	})
	if e != nil {
		return result, e
	}
	genesis, e := c.Source.Hash(ctx, 0)
	if e != nil {
		return result, e
	}
	if genesis != *chaincfg.RegressionNetParams.GenesisHash {
		return result, c.fence(revision, page, "verified source genesis mismatch")
	}
	captured, e := c.Source.Hash(ctx, int64(tip.Height))
	if e != nil {
		return result, e
	}
	if !bytes.Equal(captured[:], tip.Hash) {
		return result, ErrChanged
	}
	if page.Tip.Height > tip.Height {
		return result, ErrNotAligned
	}
	accepted, e := c.Source.Hash(ctx, int64(page.Tip.Height))
	if e != nil {
		return result, e
	}
	if !bytes.Equal(accepted[:], page.Tip.Hash) {
		return result, ErrNotAligned
	}
	if len(old) == 0 {
		return result, nil
	}
	n := int64(len(old) - 1)
	if n > int64(tip.Height) {
		n = int64(tip.Height)
	}
	ancestor := int64(-1)
	for checked := uint32(0); n >= 0 && checked < c.MaxDepth; checked++ {
		if e = ctx.Err(); e != nil {
			return result, e
		}
		hash, e := c.Source.Hash(ctx, n)
		if e != nil {
			return result, e
		}
		if hash == old[n] {
			ancestor = n
			break
		}
		n--
	}
	if ancestor < 0 {
		return result, c.fence(revision, page, "common ancestor unavailable within admitted recovery depth")
	}
	next := uint32(ancestor + 1)
	if ancestor < int64(page.Anchor.Height) {
		return result, c.fence(revision, page, "reorg crosses immutable scan anchor")
	}
	result.Next = next
	if next == uint32(len(old)) {
		return result, nil
	}
	// Recheck both endpoints. A racing header selection retries this snapshot,
	// never restarts a live source or rewrites checkpoints based on stale reads.
	again, e := c.Source.Hash(ctx, int64(tip.Height))
	if e != nil {
		return result, e
	}
	if again != captured {
		return result, ErrChanged
	}
	parent, e := c.Source.Hash(ctx, ancestor)
	if e != nil {
		return result, e
	}
	if parent != old[ancestor] {
		return result, ErrChanged
	}
	orphaned := make(map[chainhash.Hash]bool, len(old)-int(next))
	for _, hash := range old[next:] {
		orphaned[hash] = true
	}
	_, e = c.DB.Update(revision, func(tx *store.Tx) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		if e := safety.Check(tx); e != nil {
			return e
		}
		invalid, e := certification.StageRewind(tx, next, old, page.Tip)
		if e != nil {
			return e
		}
		if e = backfill.StageRewind(tx, page, next); e != nil {
			return e
		}
		if e = outbox.Invalidate(tx, c.Account, func(v outbox.Item) (bool, error) { return certification.InvalidatedBy(v, orphaned, invalid) }); e != nil {
			return e
		}
		if e = history.StageRewind(tx, next); e != nil {
			return e
		}
		body, e := json.Marshal(event{Before: revision, Next: next, SourceTip: tip, Orphaned: old[next:]})
		if e != nil {
			return e
		}
		if e = tx.Put([]byte(fmt.Sprintf("recovery/v1/event/%020d", revision)), body); e != nil {
			return e
		}
		if c.beforeCommit != nil {
			return c.beforeCommit(tx)
		}
		return nil
	})
	if e != nil {
		if errors.Is(e, history.ErrHistory) || errors.Is(e, backfill.ErrState) || errors.Is(e, certification.ErrState) || errors.Is(e, store.ErrCorrupt) {
			return result, errors.Join(e, c.fence(revision, page, "persistent recovery audit failed"))
		}
		return result, e
	}
	result.Changed = true
	result.Orphans = uint32(len(old)) - next
	return result, nil
}
