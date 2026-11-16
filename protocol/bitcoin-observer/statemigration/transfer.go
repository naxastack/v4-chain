// Package statemigration copies observer data through its atomic Store port.
// It does not discover a chain, repair source state, publish a binding or send
// transactions. The business owner supplies source audits and finalization.
package statemigration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"

	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

var ErrState = errors.New("migration state or copied data mismatch")
var ErrIncomplete = errors.New("observer migration is incomplete; startup refused")
var stateKey = []byte("migration/v2/state")

type Stamp struct {
	Config     store.Config
	Revision   uint64
	Records    uint32
	Bytes      uint64
	Digest, ID [32]byte
}
type State struct {
	Format        uint32
	Source        Stamp
	Target        store.Config
	Context       [32]byte
	CopiedRecords uint32
	CopiedBytes   uint64
	LastKey       []byte
	PrefixDigest  [32]byte
	Complete      bool
}
type Options struct {
	Context      [32]byte
	BatchRecords uint32
	ExtraKeys    []string
	Finalize     func(*store.Tx) error
	BeforeCommit func(*store.Tx) error
}
type row struct{ key, value []byte }

func seed() [32]byte { return sha256.Sum256([]byte("naxa/observer/migration/kv/v1\x00")) }
func nextDigest(previous [32]byte, key, value []byte) (out [32]byte) {
	h := sha256.New()
	h.Write(previous[:])
	var frame [8]byte
	binary.BigEndian.PutUint32(frame[:4], uint32(len(key)))
	h.Write(frame[:4])
	h.Write(key)
	binary.BigEndian.PutUint64(frame[:], uint64(len(value)))
	h.Write(frame[:])
	h.Write(value)
	h.Sum(out[:0])
	return
}
func stampID(s Stamp) [32]byte {
	s.ID = [32]byte{}
	body, _ := json.Marshal(s)
	return sha256.Sum256(append([]byte("naxa/observer/migration/stamp/v1\x00"), body...))
}
func decode(raw []byte, v any) error {
	if len(raw) == 0 || len(raw) > 16<<10 {
		return ErrState
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return ErrState
	}
	if d.Decode(new(any)) != io.EOF {
		return ErrState
	}
	return nil
}
func Inspect(ctx context.Context, source *store.Store) (Stamp, error) {
	var out Stamp
	if source == nil {
		return out, store.ErrConfig
	}
	if e := ctx.Err(); e != nil {
		return out, e
	}
	config, e := source.RecordedConfig()
	if e != nil {
		return out, e
	}
	out.Config = config
	out.Digest = seed()
	e = source.View(func(v store.View) error {
		out.Revision = v.Revision
		return v.ForEach(nil, func(k, b []byte) error {
			if e := ctx.Err(); e != nil {
				return e
			}
			if bytes.Equal(k, stateKey) {
				return ErrState
			}
			out.Records++
			out.Bytes += uint64(len(k) + len(b))
			out.Digest = nextDigest(out.Digest, k, b)
			if out.Records > v.Records || out.Bytes > v.Bytes {
				return ErrState
			}
			return nil
		})
	})
	if e != nil {
		return Stamp{}, e
	}
	e = source.View(func(v store.View) error {
		if v.Revision != out.Revision || v.Records != out.Records || v.Bytes != out.Bytes {
			return ErrState
		}
		return nil
	})
	if e != nil {
		return Stamp{}, e
	}
	out.ID = stampID(out)
	return out, nil
}
func ReadState(r interface{ Get([]byte) ([]byte, error) }) (State, bool, error) {
	raw, e := r.Get(stateKey)
	if e != nil {
		return State{}, false, e
	}
	if raw == nil {
		return State{}, false, nil
	}
	var s State
	if e = decode(raw, &s); e != nil {
		return s, true, e
	}
	if s.Format != 1 || s.Source.ID != stampID(s.Source) || s.CopiedRecords > s.Source.Records || s.CopiedBytes > s.Source.Bytes || len(s.LastKey) > 512 || s.CopiedRecords == 0 && len(s.LastKey) != 0 || s.CopiedRecords > 0 && len(s.LastKey) == 0 {
		return s, true, ErrState
	}
	if s.CopiedRecords == 0 && (s.CopiedBytes != 0 || s.PrefixDigest != seed()) {
		return s, true, ErrState
	}
	if s.Complete && (s.CopiedRecords != s.Source.Records || s.CopiedBytes != s.Source.Bytes || s.PrefixDigest != s.Source.Digest) {
		return s, true, ErrState
	}
	return s, true, nil
}
func putState(tx *store.Tx, s State) error {
	body, e := json.Marshal(s)
	if e != nil {
		return e
	}
	return tx.Put(stateKey, body)
}
func update(target *store.Store, fn func(*store.Tx) error) error {
	var rev uint64
	if e := target.View(func(v store.View) error { rev = v.Revision; return nil }); e != nil {
		return e
	}
	_, e := target.Update(rev, fn)
	return e
}
func EnsureOperational(target *store.Store, expected *[32]byte) error {
	cfg, e := target.RecordedConfig()
	if e != nil {
		return e
	}
	return target.View(func(v store.View) error {
		s, present, e := ReadState(v)
		if e != nil {
			return e
		}
		if !present {
			if expected != nil {
				return ErrIncomplete
			}
			return nil
		}
		if !s.Complete {
			return ErrIncomplete
		}
		if s.Target != cfg || expected != nil && s.Source.ID != *expected {
			return ErrState
		}
		return nil
	})
}

// Transfer holds a stable source view while committing bounded target batches.
// It copies exact original keys and values; it never updates the source. A
// cancelled/failed batch leaves a durable prefix and no completion marker.
func Transfer(ctx context.Context, source, target *store.Store, stamp Stamp, options Options) (State, error) {
	if source == nil || target == nil || source == target {
		return State{}, store.ErrConfig
	}
	actual, e := Inspect(ctx, source)
	if e != nil {
		return State{}, e
	}
	if actual != stamp {
		return State{}, ErrState
	}
	config, e := target.RecordedConfig()
	if e != nil {
		return State{}, e
	}
	if options.BatchRecords == 0 {
		options.BatchRecords = 128
	}
	if options.BatchRecords > 128 {
		return State{}, store.ErrConfig
	}
	var state State
	var present bool
	e = target.View(func(v store.View) error {
		var e error
		state, present, e = ReadState(v)
		if e != nil {
			return e
		}
		if !present && v.Records != 0 {
			return ErrState
		}
		return nil
	})
	if e != nil {
		return State{}, e
	}
	if !present {
		state = State{Format: 1, Source: stamp, Target: config, Context: options.Context, PrefixDigest: seed()}
		if e = update(target, func(tx *store.Tx) error { return putState(tx, state) }); e != nil {
			return state, e
		}
	}
	if state.Source != stamp || state.Target != config || state.Context != options.Context {
		return state, ErrState
	}
	if !state.Complete {
		e = copyBatches(ctx, source, target, stamp, options, &state)
		if e != nil {
			return state, e
		}
	}
	if e = verify(ctx, source, target, stamp, options.ExtraKeys); e != nil {
		return state, e
	}
	if state.Complete {
		return state, nil
	}
	if state.CopiedRecords != stamp.Records || state.CopiedBytes != stamp.Bytes || state.PrefixDigest != stamp.Digest {
		return state, ErrState
	}
	completed := state
	completed.Complete = true
	e = update(target, func(tx *store.Tx) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		if options.Finalize != nil {
			if e := options.Finalize(tx); e != nil {
				return e
			}
		}
		return putState(tx, completed)
	})
	if e != nil {
		return state, e
	}
	return completed, nil
}
func copyBatches(ctx context.Context, source, target *store.Store, stamp Stamp, options Options, state *State) error {
	digest := seed()
	var seen uint32
	var size uint64
	batch := make([]row, 0, options.BatchRecords)
	batchBytes := 0
	checkpoint := state.CopiedRecords == 0
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		next := *state
		for _, v := range batch {
			next.CopiedRecords++
			next.CopiedBytes += uint64(len(v.key) + len(v.value))
			next.PrefixDigest = nextDigest(next.PrefixDigest, v.key, v.value)
			next.LastKey = bytes.Clone(v.key)
		}
		e := update(target, func(tx *store.Tx) error {
			if e := ctx.Err(); e != nil {
				return e
			}
			for _, v := range batch {
				if e := tx.Put(v.key, v.value); e != nil {
					return e
				}
			}
			if e := putState(tx, next); e != nil {
				return e
			}
			if options.BeforeCommit != nil {
				return options.BeforeCommit(tx)
			}
			return nil
		})
		if e != nil {
			return e
		}
		*state = next
		clear(batch)
		batch = batch[:0]
		batchBytes = 0
		return nil
	}
	e := source.View(func(v store.View) error {
		if v.Revision != stamp.Revision {
			return ErrState
		}
		e := v.ForEach(nil, func(k, b []byte) error {
			if e := ctx.Err(); e != nil {
				return e
			}
			seen++
			size += uint64(len(k) + len(b))
			digest = nextDigest(digest, k, b)
			if seen <= state.CopiedRecords && !checkpoint {
				if e := target.View(func(v store.View) error {
					got, e := v.Get(k)
					if e != nil {
						return e
					}
					if !bytes.Equal(got, b) {
						return ErrState
					}
					return nil
				}); e != nil {
					return e
				}
				if seen == state.CopiedRecords {
					if !bytes.Equal(k, state.LastKey) || size != state.CopiedBytes || digest != state.PrefixDigest {
						return ErrState
					}
					checkpoint = true
				}
				return nil
			}
			if !checkpoint {
				return ErrState
			}
			n := len(k) + len(b)
			if batchBytes+n > 1<<20 {
				if e := flush(); e != nil {
					return e
				}
			}
			batch = append(batch, row{k, b})
			batchBytes += n
			if len(batch) >= int(options.BatchRecords) || batchBytes >= 1<<20 {
				return flush()
			}
			return nil
		})
		if e != nil {
			return e
		}
		if !checkpoint || seen != stamp.Records || size != stamp.Bytes || digest != stamp.Digest {
			return ErrState
		}
		return flush()
	})
	return e
}
func verify(ctx context.Context, source, target *store.Store, stamp Stamp, extra []string) error {
	return source.View(func(src store.View) error {
		if src.Revision != stamp.Revision {
			return ErrState
		}
		return target.View(func(dst store.View) error {
			var records uint32
			var size uint64
			digest := seed()
			e := dst.ForEach(nil, func(k, b []byte) error {
				if e := ctx.Err(); e != nil {
					return e
				}
				if bytes.Equal(k, stateKey) {
					return nil
				}
				want, e := src.Get(k)
				if e != nil {
					return e
				}
				if want == nil {
					for _, key := range extra {
						if string(k) == key {
							return nil
						}
					}
					return ErrState
				}
				if !bytes.Equal(want, b) {
					return ErrState
				}
				records++
				size += uint64(len(k) + len(b))
				digest = nextDigest(digest, k, b)
				return nil
			})
			if e != nil {
				return e
			}
			if records != stamp.Records || size != stamp.Bytes || digest != stamp.Digest {
				return ErrState
			}
			return nil
		})
	})
}

// Prepare reserves an empty target as explicitly incomplete even in --check
// mode. A node cannot mistake a checked-but-not-copied target for a fresh DB.
func Prepare(ctx context.Context, target *store.Store, stamp Stamp, owner [32]byte) (State, error) {
	if e := ctx.Err(); e != nil {
		return State{}, e
	}
	if stamp.ID != stampID(stamp) {
		return State{}, ErrState
	}
	cfg, e := target.RecordedConfig()
	if e != nil {
		return State{}, e
	}
	var s State
	var exists bool
	e = target.View(func(v store.View) error {
		var e error
		s, exists, e = ReadState(v)
		if e != nil {
			return e
		}
		if !exists && v.Records != 0 {
			return ErrState
		}
		return nil
	})
	if e != nil {
		return State{}, e
	}
	if exists {
		if s.Source != stamp || s.Target != cfg || s.Context != owner {
			return State{}, ErrState
		}
		return s, nil
	}
	s = State{Format: 1, Source: stamp, Target: cfg, Context: owner, PrefixDigest: seed()}
	e = update(target, func(tx *store.Tx) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		return putState(tx, s)
	})
	return s, e
}
