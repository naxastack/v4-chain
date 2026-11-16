package reorg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

var ErrScanStartWaiting = errors.New("scan-start ancestry unavailable; wait")

type scanStartSearch struct {
	Original, Cursor, Selected, Resolved registry.Point
	Ready                                bool
	State                                string
}

// ResolveScanStart walks an old, hash-bound branch without invalidating an
// address. Search is durable and bounded; missing blocks never imply success.
func ResolveScanStart(ctx context.Context, db *store.Store, source history.Source, original, selected registry.Point, limit uint32) (registry.Point, error) {
	if db == nil || source == nil || len(original.Hash) != 32 || len(selected.Hash) != 32 || limit == 0 || limit > 128 {
		return registry.Point{}, store.ErrConfig
	}
	if err := ctx.Err(); err != nil {
		return registry.Point{}, err
	}
	key := []byte(fmt.Sprintf("reorg/scan-start/%x", original.Hash))
	state := scanStartSearch{Original: original, Cursor: original, Selected: selected, State: "Searching"}
	var revision uint64
	err := db.View(func(v store.View) error {
		revision = v.Revision
		b, e := v.Get(key)
		if e != nil || b == nil {
			return e
		}
		return json.Unmarshal(b, &state)
	})
	if err != nil {
		return registry.Point{}, err
	}
	if state.Original.Height != original.Height || !bytes.Equal(state.Original.Hash, original.Hash) {
		return registry.Point{}, store.ErrCorrupt
	}
	// Extension keeps progress. A changed fork invalidates only search progress.
	if state.Selected.Height > selected.Height {
		state = scanStartSearch{Original: original, Cursor: original, Selected: selected}
	} else {
		old, e := source.Hash(ctx, int64(state.Selected.Height))
		if e != nil {
			return registry.Point{}, e
		}
		if !bytes.Equal(old[:], state.Selected.Hash) {
			state = scanStartSearch{Original: original, Cursor: original, Selected: selected}
		}
	}
	if state.Cursor.Height > original.Height || len(state.Cursor.Hash) != 32 {
		return registry.Point{}, store.ErrCorrupt
	}
	if state.Ready {
		if len(state.Resolved.Hash) != 32 || state.Resolved.Height > original.Height || state.Resolved.Height > selected.Height {
			return registry.Point{}, store.ErrCorrupt
		}
		hash, err := source.Hash(ctx, int64(state.Resolved.Height))
		if err != nil {
			return registry.Point{}, err
		}
		if !bytes.Equal(hash[:], state.Resolved.Hash) {
			return registry.Point{}, store.ErrCorrupt
		}
	}
	state.Selected = selected
	var waiting error
	for n := uint32(0); n < limit && !state.Ready; n++ {
		if e := ctx.Err(); e != nil {
			return registry.Point{}, e
		}
		if state.Cursor.Height <= selected.Height {
			hash, e := source.Hash(ctx, int64(state.Cursor.Height))
			if e != nil {
				return registry.Point{}, e
			}
			if bytes.Equal(hash[:], state.Cursor.Hash) {
				state.Resolved = state.Cursor
				state.Ready = true
				state.State = "Ready"
				break
			}
		}
		if state.Cursor.Height == 0 {
			return registry.Point{}, store.ErrCorrupt
		}
		var hash chainhash.Hash
		copy(hash[:], state.Cursor.Hash)
		var raw []byte
		var found bool
		e := db.View(func(v store.View) error {
			var err error
			raw, found, err = history.RetainedBlockFrom(v, hash)
			return err
		})
		if e != nil {
			return registry.Point{}, e
		}
		if !found {
			raw, e = source.Block(ctx, hash)
		}
		if e != nil {
			waiting = errors.Join(ErrScanStartWaiting, e)
			state.State = "WaitingHistory"
			break
		}
		if len(raw) > 4<<20 {
			return registry.Point{}, store.ErrCorrupt
		}
		var header wire.BlockHeader
		if e = header.Deserialize(bytes.NewReader(raw)); e != nil || header.BlockHash() != hash {
			return registry.Point{}, store.ErrCorrupt
		}
		state.Cursor = registry.Point{Height: state.Cursor.Height - 1, Hash: append([]byte(nil), header.PrevBlock[:]...)}
		state.State = "Searching"
	}
	tip, e := source.Hash(ctx, int64(selected.Height))
	if e != nil {
		return registry.Point{}, e
	}
	if !bytes.Equal(tip[:], selected.Hash) {
		return registry.Point{}, ErrChanged
	}
	_, err = db.Update(revision, func(tx *store.Tx) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		b, e := json.Marshal(state)
		if e != nil {
			return e
		}
		return tx.Put(key, b)
	})
	if err != nil {
		return registry.Point{}, err
	}
	if waiting != nil {
		return registry.Point{}, waiting
	}
	if !state.Ready {
		return registry.Point{}, ErrScanStartWaiting
	}
	return state.Resolved, nil
}
