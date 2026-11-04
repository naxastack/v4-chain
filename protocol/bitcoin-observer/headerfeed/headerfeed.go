// Package headerfeed preserves selected P2P block/header publication work
// independently of D11 business-tip alignment. It never switches business
// references, qualifies coverage, signs messages or issues assets.
package headerfeed

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

var ErrState = errors.New("invalid durable header publication state")
var ErrChanged = errors.New("captured P2P publication selection changed")
var prefixKey = []byte("headerfeed/v1/prefix")
var bindingKey = []byte("headerfeed/v1/account")

type prefix struct {
	Format uint32
	Hashes []chainhash.Hash
}
type Worker struct {
	DB      *store.Store
	Source  history.Source
	Account string
}

// Done means local raw blocks and Header work exist through this captured tip.
// It does not mean chain acceptance, qualified coverage or business selection.
type Progress struct {
	Next uint32
	Done bool
}

func load(r interface{ Get([]byte) ([]byte, error) }, account string) (prefix, error) {
	raw, e := r.Get(prefixKey)
	if e != nil {
		return prefix{}, e
	}
	bound, e := r.Get(bindingKey)
	if e != nil {
		return prefix{}, e
	}
	if raw == nil {
		if bound != nil {
			return prefix{}, ErrState
		}
		return prefix{Format: 1}, nil
	}
	if !bytes.Equal(bound, []byte(account)) {
		return prefix{}, ErrState
	}
	var p prefix
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e = d.Decode(&p); e != nil {
		return p, ErrState
	}
	if e = d.Decode(new(any)); e != io.EOF {
		return p, ErrState
	}
	if p.Format != 1 || len(p.Hashes) == 0 || len(p.Hashes) > history.MaxBlocks || p.Hashes[0] != *chaincfg.RegressionNetParams.GenesisHash {
		return p, ErrState
	}
	return p, nil
}
func parent(raw []byte) (chainhash.Hash, error) {
	if len(raw) < 80 {
		return chainhash.Hash{}, ErrState
	}
	var h wire.BlockHeader
	if e := h.Deserialize(bytes.NewReader(raw[:80])); e != nil {
		return chainhash.Hash{}, e
	}
	return h.PrevBlock, nil
}
func (w *Worker) Step(ctx context.Context, tip registry.Point) (Progress, error) {
	var result Progress
	if w.DB == nil || w.Source == nil || w.Account == "" || len(w.Account) > 128 || tip.Height >= history.MaxBlocks || len(tip.Hash) != 32 {
		return result, store.ErrConfig
	}
	if e := ctx.Err(); e != nil {
		return result, e
	}
	var revision uint64
	var p prefix
	invalidAt := history.MaxBlocks
	e := w.DB.View(func(v store.View) error {
		if e := safety.Check(v); e != nil {
			return e
		}
		revision = v.Revision
		var e error
		p, e = load(v, w.Account)
		if e != nil {
			return e
		}
		previous := chainhash.Hash{}
		for height, hash := range p.Hashes {
			if e := ctx.Err(); e != nil {
				return e
			}
			raw, e := history.ReadBlockFrom(v, hash)
			if e != nil {
				return errors.Join(ErrState, e)
			}
			prior, e := parent(raw)
			if e != nil || prior != previous {
				return ErrState
			}
			item, e := outbox.HeaderItem(*chaincfg.RegressionNetParams.GenesisHash, int64(height), hash, raw[:80])
			if e != nil {
				return e
			}
			invalid, e := outbox.CheckWorkFrom(v, w.Account, item)
			if e != nil {
				return errors.Join(ErrState, e)
			}
			if invalid && height < invalidAt {
				invalidAt = height
			}
			previous = hash
		}
		return nil
	})
	if e != nil {
		return result, e
	}
	genesis, e := w.Source.Hash(ctx, 0)
	if e != nil {
		return result, e
	}
	if genesis != *chaincfg.RegressionNetParams.GenesisHash {
		return result, store.ErrConfig
	}
	captured, e := w.Source.Hash(ctx, int64(tip.Height))
	if e != nil {
		return result, e
	}
	if !bytes.Equal(captured[:], tip.Hash) {
		return result, ErrChanged
	}
	keep := len(p.Hashes)
	if keep > int(tip.Height)+1 {
		keep = int(tip.Height) + 1
	}
	for keep > 0 {
		selected, e := w.Source.Hash(ctx, int64(keep-1))
		if e != nil {
			return result, e
		}
		if selected == p.Hashes[keep-1] {
			break
		}
		keep--
	}
	if invalidAt < keep {
		keep = invalidAt
	}
	next := uint32(keep)
	if next > tip.Height && keep == len(p.Hashes) {
		return Progress{Next: next, Done: true}, nil
	}
	current := append([]chainhash.Hash(nil), p.Hashes[:keep]...)
	var hash chainhash.Hash
	var raw []byte
	var item outbox.Item
	if next <= tip.Height {
		hash, e = w.Source.Hash(ctx, int64(next))
		if e != nil {
			return result, e
		}
		raw, e = w.Source.Block(ctx, hash)
		if e != nil {
			return result, e
		}
		prior, e := parent(raw)
		if e != nil {
			return result, e
		}
		expected := chainhash.Hash{}
		if next > 0 {
			expected = current[next-1]
		}
		if prior != expected || (next == 0 && hash != genesis) {
			return result, ErrChanged
		}
		item, e = outbox.HeaderItem(genesis, int64(next), hash, raw[:80])
		if e != nil {
			return result, e
		}
		selected, e := w.Source.Hash(ctx, int64(next))
		if e != nil {
			return result, e
		}
		if selected != hash {
			return result, ErrChanged
		}
		current = append(current, hash)
	}
	check, e := w.Source.Hash(ctx, int64(tip.Height))
	if e != nil {
		return result, e
	}
	if check != captured {
		return result, ErrChanged
	}
	if e = ctx.Err(); e != nil {
		return result, e
	}
	_, e = w.DB.Update(revision, func(tx *store.Tx) error {
		if raw != nil {
			if e := history.StageRaw(tx, hash, raw); e != nil {
				return e
			}
			if _, e := outbox.Stage(tx, w.Account, []outbox.Item{item}); e != nil {
				return e
			}
		}
		if e := ctx.Err(); e != nil {
			return e
		}
		if len(p.Hashes) == 0 {
			if e := tx.Put(bindingKey, []byte(w.Account)); e != nil {
				return e
			}
		}
		b, e := json.Marshal(prefix{Format: 1, Hashes: current})
		if e != nil {
			return e
		}
		return tx.Put(prefixKey, b)
	})
	if e != nil {
		return result, e
	}
	return Progress{Next: uint32(len(current)), Done: uint32(len(current)) > tip.Height}, nil
}
