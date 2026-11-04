package p2psource

import (
	"context"
	"errors"
	"sync"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
)

type blockSource interface {
	Hash(context.Context, int64) (chainhash.Hash, error)
	Block(context.Context, chainhash.Hash) ([]byte, error)
}

// History is a bounded in-memory prefix, not a durable scanner checkpoint.
type History = history

func NewHistory(s blockSource) *History { return newHistory(s) }

func (h *history) LocateBefore(ctx context.Context, id chainhash.Hash, height int64) (scan.Located, error) {
	return h.locate(ctx, id, height)
}

// This bounded in-memory prefix is T01, not T02 durable history or a checkpoint.
// Bounds are explicit regtest admission limits; reaching one never skips a block.
type history struct {
	mu        sync.Mutex
	source    blockSource
	heights   []chainhash.Hash
	positions map[chainhash.Hash][]scan.Located
	count     int
}

func newHistory(s blockSource) *history {
	return &history{source: s, positions: map[chainhash.Hash][]scan.Located{}}
}
func (h *history) locate(ctx context.Context, id chainhash.Hash, before int64) (scan.Located, error) {
	if !h.mu.TryLock() {
		return scan.Located{}, errors.New("historical lookup already in flight")
	}
	defer h.mu.Unlock()
	if before < 1 || before > 4096 {
		return scan.Located{}, errors.New("history height budget")
	}
	if len(h.heights) > 0 {
		last := len(h.heights) - 1
		got, err := h.source.Hash(ctx, int64(last))
		if err != nil {
			return scan.Located{}, err
		}
		if got != h.heights[last] {
			return scan.Located{}, errors.New("history reorg; reopen source to rebuild")
		}
	}
	for n := int64(len(h.heights)); n < before; n++ {
		hash, err := h.source.Hash(ctx, n)
		if err != nil {
			return scan.Located{}, err
		}
		if n == 0 && hash != *chaincfg.RegressionNetParams.GenesisHash {
			return scan.Located{}, errors.New("wrong history genesis")
		}
		raw, err := h.source.Block(ctx, hash)
		if err != nil {
			return scan.Located{}, err
		}
		parent, ids, err := scan.InspectBlock(raw, hash)
		if err != nil {
			return scan.Located{}, err
		}
		if n > 0 && parent != h.heights[n-1] {
			return scan.Located{}, errors.New("history prefix discontinuity")
		}
		if h.count+len(ids) > 65536 {
			return scan.Located{}, errors.New("history transaction budget")
		}
		// Recheck position before installing the whole block's facts.
		actual, err := h.source.Hash(ctx, n)
		if err != nil {
			return scan.Located{}, err
		}
		if actual != hash {
			return scan.Located{}, errors.New("history position changed")
		}
		for _, tx := range ids {
			h.positions[tx] = append(h.positions[tx], scan.Located{BlockHash: hash, Height: n})
		}
		h.count += len(ids)
		h.heights = append(h.heights, hash)
	}
	var result scan.Located
	matches := 0
	for _, loc := range h.positions[id] {
		if loc.Height < before {
			result = loc
			matches++
		}
	}
	if matches != 1 {
		return scan.Located{}, errors.New("missing or ambiguous historical transaction position")
	}
	return result, nil
}
