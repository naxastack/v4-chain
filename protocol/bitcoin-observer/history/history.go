// Package history persists a complete, bounded regtest transaction-position
// prefix. It proves local indexing completeness, not Bitcoin validity or credit.
package history

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

var ErrHistory = errors.New("incomplete or invalid durable history")
var prefixKey = []byte("history/v1/prefix")

const MaxBlocks = 4097
const MaxTransactions = 65536

type getter interface{ Get([]byte) ([]byte, error) }
type prefix struct {
	Format       uint32
	Hashes       []chainhash.Hash
	Transactions uint32
}
type block struct {
	Format uint32
	Raw    []byte
	IDs    []chainhash.Hash
}
type History struct{ db *store.Store }

// BoundTo allows the coordinator to reject cross-database watermarks: history
// and business commits must share the same revision/atomic storage domain.
func (h *History) BoundTo(db *store.Store) bool { return h != nil && h.db == db }

type Source interface {
	Hash(context.Context, int64) (chainhash.Hash, error)
	Block(context.Context, chainhash.Hash) ([]byte, error)
}

var ErrReorg = errors.New("selected history branch changed; coordinated recovery required")

// Extend obtains exactly the next full block from the P2P port. It rechecks
// selected positions before committing. A subsequent fork is detected on the
// next iteration; extending history never advances any business watermark.
func (h *History) Extend(ctx context.Context, s Source) (uint64, error) {
	return h.ExtendStaged(ctx, s, nil)
}

// BlockStage adds forward work to the same atomic commit as the selected block.
// It must not reenter the store or perform network I/O inside the transaction.
type BlockStage func(*store.Tx, uint32, chainhash.Hash, []byte) error

func (h *History) ExtendStaged(ctx context.Context, s Source, stage BlockStage) (uint64, error) {
	if s == nil {
		return 0, store.ErrConfig
	}
	var p prefix
	var revision uint64
	e := h.db.View(func(v store.View) error { var e error; p, e = loadPrefix(v); revision = v.Revision; return e })
	if e != nil {
		return 0, e
	}
	if len(p.Hashes) >= MaxBlocks {
		return 0, store.ErrBudget
	}
	if len(p.Hashes) > 0 {
		hash, e := s.Hash(ctx, int64(len(p.Hashes)-1))
		if e != nil {
			return 0, e
		}
		if hash != p.Hashes[len(p.Hashes)-1] {
			return 0, ErrReorg
		}
	}
	height := int64(len(p.Hashes))
	hash, e := s.Hash(ctx, height)
	if e != nil {
		return 0, e
	}
	data, e := s.Block(ctx, hash)
	if e != nil {
		return 0, e
	}
	actual, e := s.Hash(ctx, height)
	if e != nil {
		return 0, e
	}
	if actual != hash {
		return 0, ErrReorg
	}
	if e = ctx.Err(); e != nil {
		return 0, e
	}
	return h.AppendStaged(revision, uint32(height), hash, data, stage)
}
func blockKey(hash chainhash.Hash) []byte { return []byte("history/v1/block/" + hash.String()) }
func decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return ErrHistory
	}
	if e := d.Decode(new(any)); e != io.EOF {
		return ErrHistory
	}
	return nil
}
func loadPrefix(r getter) (prefix, error) {
	b, e := r.Get(prefixKey)
	if e != nil {
		return prefix{}, e
	}
	if b == nil {
		return prefix{Format: 1}, nil
	}
	var p prefix
	if e = decode(b, &p); e != nil {
		return p, e
	}
	if p.Format != 1 || len(p.Hashes) > MaxBlocks || p.Transactions > MaxTransactions || (len(p.Hashes) == 0 && p.Transactions != 0) {
		return p, ErrHistory
	}
	if len(p.Hashes) > 0 && p.Hashes[0] != *chaincfg.RegressionNetParams.GenesisHash {
		return p, ErrHistory
	}
	return p, nil
}
func loadBlock(r getter, hash chainhash.Hash) (block, chainhash.Hash, error) {
	b, e := r.Get(blockKey(hash))
	if e != nil {
		return block{}, chainhash.Hash{}, e
	}
	var v block
	if e = decode(b, &v); e != nil {
		return v, chainhash.Hash{}, e
	}
	parent, ids, e := scan.InspectBlock(v.Raw, hash)
	if e != nil || v.Format != 1 || len(ids) != len(v.IDs) {
		return v, parent, ErrHistory
	}
	for n := range ids {
		if ids[n] != v.IDs[n] {
			return v, parent, ErrHistory
		}
	}
	return v, parent, nil
}

// New audits every selected block and all indexed transaction positions before
// exposing a recovered prefix. Missing data is never silently redownloaded away.
func New(db *store.Store) (*History, error) {
	if db == nil {
		return nil, store.ErrConfig
	}
	e := db.View(func(v store.View) error {
		p, e := loadPrefix(v)
		if e != nil {
			return e
		}
		var count uint64
		for n, hash := range p.Hashes {
			b, parent, e := loadBlock(v, hash)
			if e != nil {
				return e
			}
			if (n == 0 && parent != (chainhash.Hash{})) || (n > 0 && parent != p.Hashes[n-1]) {
				return ErrHistory
			}
			count += uint64(len(b.IDs))
		}
		if count != uint64(p.Transactions) {
			return ErrHistory
		}
		return nil
	})
	if e != nil {
		return nil, e
	}
	return &History{db: db}, nil
}
func (h *History) Next() (uint32, error) {
	var n uint32
	e := h.db.View(func(v store.View) error { p, e := loadPrefix(v); n = uint32(len(p.Hashes)); return e })
	return n, e
}
func (h *History) Hash(ctx context.Context, height int64) (chainhash.Hash, error) {
	var hash chainhash.Hash
	if e := ctx.Err(); e != nil {
		return hash, e
	}
	e := h.db.View(func(v store.View) error {
		p, e := loadPrefix(v)
		if e != nil {
			return e
		}
		if height < 0 || height >= int64(len(p.Hashes)) {
			return ErrHistory
		}
		hash = p.Hashes[height]
		return nil
	})
	return hash, e
}
func (h *History) Block(ctx context.Context, hash chainhash.Hash) ([]byte, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	var raw []byte
	e := h.db.View(func(v store.View) error { b, _, e := loadBlock(v, hash); raw = bytes.Clone(b.Raw); return e })
	return raw, e
}
func (h *History) Locate(context.Context, chainhash.Hash) (scan.Located, error) {
	return scan.Located{}, ErrHistory
}
func (h *History) LocateBefore(ctx context.Context, id chainhash.Hash, height int64, _ uint32) (scan.Located, error) {
	var result scan.Located
	matches := 0
	e := h.db.View(func(v store.View) error {
		p, e := loadPrefix(v)
		if e != nil {
			return e
		}
		if height < 1 || height > int64(len(p.Hashes)) {
			return ErrHistory
		}
		for n := int64(0); n < height; n++ {
			if e = ctx.Err(); e != nil {
				return e
			}
			b, _, e := loadBlock(v, p.Hashes[n])
			if e != nil {
				return e
			}
			for _, tx := range b.IDs {
				if tx == id {
					result = scan.Located{BlockHash: p.Hashes[n], Height: n}
					matches++
				}
			}
		}
		if matches != 1 {
			return ErrHistory
		}
		return nil
	})
	return result, e
}

// Append atomically installs a full block, every transaction position (the ID's
// array index), and its prefix. Caller must recheck P2P selected height/hash.
func (h *History) Append(expected uint64, height uint32, hash chainhash.Hash, raw []byte) (uint64, error) {
	return h.AppendStaged(expected, height, hash, raw, nil)
}

// AppendStaged preserves all-or-nothing publication, including queue capacity
// failures. Header staging does not certify Bitcoin validity or registry facts.
func (h *History) AppendStaged(expected uint64, height uint32, hash chainhash.Hash, raw []byte, stage BlockStage) (uint64, error) {
	parent, ids, b, e := encodeBlock(hash, raw)
	if e != nil {
		return 0, e
	}
	return h.db.Update(expected, func(tx *store.Tx) error {
		p, e := loadPrefix(tx)
		if e != nil {
			return e
		}
		if height != uint32(len(p.Hashes)) || len(p.Hashes) >= MaxBlocks || uint64(p.Transactions)+uint64(len(ids)) > MaxTransactions {
			return ErrHistory
		}
		if height == 0 {
			if hash != *chaincfg.RegressionNetParams.GenesisHash || parent != (chainhash.Hash{}) {
				return ErrHistory
			}
		} else if parent != p.Hashes[height-1] {
			return ErrHistory
		}
		if e = stageBlock(tx, hash, b); e != nil {
			return e
		}
		p.Hashes = append(p.Hashes, hash)
		p.Transactions += uint32(len(ids))
		data, e := json.Marshal(p)
		if e != nil {
			return e
		}
		if e = tx.Put(prefixKey, data); e != nil {
			return e
		}
		if stage != nil {
			return stage(tx, height, hash, bytes.Clone(raw[:80]))
		}
		return nil
	})
}

func encodeBlock(hash chainhash.Hash, raw []byte) (parent chainhash.Hash, ids []chainhash.Hash, encoded []byte, err error) {
	parent, ids, err = scan.InspectBlock(raw, hash)
	if err != nil {
		return
	}
	encoded, err = json.Marshal(block{Format: 1, Raw: raw, IDs: ids})
	return
}
func stageBlock(tx *store.Tx, hash chainhash.Hash, encoded []byte) error {
	prior, e := tx.Get(blockKey(hash))
	if e != nil {
		return e
	}
	if prior != nil {
		if !bytes.Equal(prior, encoded) {
			return ErrHistory
		}
		return nil
	}
	return tx.Put(blockKey(hash), encoded)
}

// StageRaw preserves a complete immutable source block and its actual position
// IDs without selecting it for business history. Fork header publication may
// use it before D11 switches tips; it grants no scan/coverage/credit watermark.
func StageRaw(tx *store.Tx, hash chainhash.Hash, raw []byte) error {
	if tx == nil {
		return store.ErrConfig
	}
	_, _, encoded, e := encodeBlock(hash, raw)
	if e != nil {
		return e
	}
	return stageBlock(tx, hash, encoded)
}

// Rewind only changes selected history references and keeps all old raw blocks
// and positions. Business watermarks/outbox must be invalidated by the caller's
// reorg coordinator before it resumes any business scan (not implemented here).
func (h *History) Rewind(expected uint64, next uint32) (uint64, error) {
	return h.db.Update(expected, func(tx *store.Tx) error {
		return StageRewind(tx, next)
	})
}

// Selected and ReadBlockFrom operate on an existing consistent read/write
// transaction, without reentering the store from a component callback.
func Selected(r interface{ Get([]byte) ([]byte, error) }) ([]chainhash.Hash, error) {
	p, e := loadPrefix(r)
	if e != nil {
		return nil, e
	}
	return append([]chainhash.Hash(nil), p.Hashes...), nil
}
func ReadBlockFrom(r interface{ Get([]byte) ([]byte, error) }, hash chainhash.Hash) ([]byte, error) {
	b, _, e := loadBlock(r, hash)
	if e != nil {
		return nil, e
	}
	return bytes.Clone(b.Raw), nil
}

// StageRewind participates in the coordinator's single transaction with
// address/candidate/receipt invalidation. It never deletes retained evidence.
func StageRewind(tx *store.Tx, next uint32) error {
	if tx == nil {
		return store.ErrConfig
	}
	p, e := loadPrefix(tx)
	if e != nil {
		return e
	}
	if next > uint32(len(p.Hashes)) {
		return ErrHistory
	}
	var count uint32
	for _, hash := range p.Hashes[:next] {
		b, _, e := loadBlock(tx, hash)
		if e != nil {
			return e
		}
		count += uint32(len(b.IDs))
	}
	p.Hashes = p.Hashes[:next]
	p.Transactions = count
	b, e := json.Marshal(p)
	if e != nil {
		return e
	}
	return tx.Put(prefixKey, b)
}

// RetainedBlockFrom distinguishes a missing old branch from a corrupt DB row.
func RetainedBlockFrom(r interface{ Get([]byte) ([]byte, error) }, hash chainhash.Hash) ([]byte, bool, error) {
	b, err := r.Get(blockKey(hash))
	if err != nil {
		return nil, false, err
	}
	if b == nil {
		return nil, false, nil
	}
	raw, err := ReadBlockFrom(r, hash)
	return raw, true, err
}
