package certification

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/backfill"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

// V2Worker emits only existing header/evidence envelopes. Each pinned registry
// view owns its progress, without global active/superseded coverage scopes.
// Reader lifetime belongs to the caller. Target, when present, is separately
// captured from the verified current fork and never rewrites source provenance.
type V2Worker struct {
	DB             *store.Store
	History        *history.History
	Reader         registry.RegistryScriptReader
	Chain, Account string
	Target         *registry.Point
	beforeCommit   func(*store.Tx) error
}
type evidenceProgressV2 struct {
	Start      registry.Point
	Format     uint32
	View       [32]byte
	NextHeight uint32
	LastHash   chainhash.Hash
	Target     registry.Point
}
type evidenceArchiveV2 struct {
	Source     registry.SnapshotRefV2
	FactDigest [32]byte
	Sequences  []uint64
}

func evidenceKeyV2(id [32]byte) []byte {
	return []byte("evidence/v2/" + hex.EncodeToString(id[:]) + "/progress")
}
func evidenceArchiveKeyV2(id [32]byte, height uint32, hash chainhash.Hash) []byte {
	return []byte(fmt.Sprintf("evidence/v2/%x/archive/%010d/%s", id, height, hash))
}
func (v *V2Worker) Step(ctx context.Context) (Progress, error) {
	if v.DB == nil || v.History == nil || !v.History.BoundTo(v.DB) || v.Reader == nil || v.Chain == "" || v.Account == "" || len(v.Account) > 128 {
		return Progress{}, store.ErrConfig
	}
	if e := ctx.Err(); e != nil {
		return Progress{}, e
	}
	ref := v.Reader.Ref()
	id, e := ref.ContentViewID()
	if e != nil || ref.Manifest.ChainID != v.Chain || ref.Manifest.Paused {
		return Progress{}, ErrState
	}
	page := registry.PageFromV2(ref)
	if v.Target != nil {
		page.Tip = registry.Point{Height: v.Target.Height, Hash: bytes.Clone(v.Target.Hash)}
	}
	if page.Tip.Height >= history.MaxBlocks || len(page.Tip.Hash) != 32 {
		return Progress{}, store.ErrConfig
	}
	state := evidenceProgressV2{Start: page.Anchor, Format: 2, View: id, Target: page.Tip, NextHeight: page.Anchor.Height}
	if page.Anchor.Height > 0 {
		hash, e := v.History.Hash(ctx, int64(page.Anchor.Height)-1)
		if e != nil {
			return Progress{}, e
		}
		state.LastHash = hash
	}
	var revision uint64
	e = v.DB.View(func(r store.View) error {
		revision = r.Revision
		if e := safety.Check(r); e != nil {
			return e
		}
		raw, e := r.Get(evidenceKeyV2(id))
		if e != nil || raw == nil {
			return e
		}
		return decode(raw, &state)
	})
	if e != nil {
		return Progress{}, e
	}
	if state.Format != 2 || state.View != id || len(state.Start.Hash) != 32 {
		return Progress{}, ErrState
	}
	if state.Start.Height != page.Anchor.Height || !bytes.Equal(state.Start.Hash, page.Anchor.Hash) {
		if page.Anchor.Height > state.Start.Height {
			return Progress{}, ErrState
		}
		state = evidenceProgressV2{Start: page.Anchor, Format: 2, View: id, Target: page.Tip, NextHeight: page.Anchor.Height}
		if page.Anchor.Height > 0 {
			hash, e := v.History.Hash(ctx, int64(page.Anchor.Height)-1)
			if e != nil {
				return Progress{}, e
			}
			state.LastHash = hash
		}
	}
	if state.Format != 2 || state.View != id || state.NextHeight > page.Tip.Height+1 || state.NextHeight == 0 && state.LastHash != (chainhash.Hash{}) {
		return Progress{}, ErrState
	}
	if state.Target.Height > page.Tip.Height || state.Target.Height == page.Tip.Height && !bytes.Equal(state.Target.Hash, page.Tip.Hash) {
		return Progress{}, history.ErrReorg
	}
	if state.NextHeight > 0 {
		last, e := v.History.Hash(ctx, int64(state.NextHeight)-1)
		if e != nil {
			return Progress{}, e
		}
		if last != state.LastHash {
			return Progress{}, history.ErrReorg
		}
	}
	target, e := v.History.Hash(ctx, int64(page.Tip.Height))
	if e != nil {
		return Progress{}, e
	}
	if !bytes.Equal(target[:], page.Tip.Hash) {
		return Progress{}, history.ErrReorg
	}
	if e = v.audit(ctx, id, page, state, revision); e != nil {
		return Progress{}, e
	}
	progress := Progress{Stream: id, NextHeight: state.NextHeight, Done: state.NextHeight > page.Tip.Height}
	if progress.Done {
		return progress, nil
	}
	fact, e := backfill.ReadFact(v.DB, page, state.NextHeight)
	if e != nil {
		return Progress{}, e
	}
	g := chaincfg.RegressionNetParams.GenesisHash
	if fact.Height != int64(state.NextHeight) || fact.GenesisHash != *g || state.NextHeight == 0 && fact.Hash != *g || state.NextHeight > 0 && fact.Parent != state.LastHash {
		return Progress{}, ErrState
	}
	items, e := evidenceItemsV2(fact)
	if e != nil {
		return Progress{}, e
	}
	height := state.NextHeight
	state.NextHeight++
	state.LastHash = fact.Hash
	state.Target = page.Tip
	body, e := json.Marshal(fact)
	if e != nil {
		return Progress{}, e
	}
	_, e = v.DB.Update(revision, func(tx *store.Tx) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		if e := safety.Check(tx); e != nil {
			return e
		}
		sequences, e := outbox.Stage(tx, v.Account, items)
		if e != nil {
			return e
		}
		archive := evidenceArchiveV2{Source: *fact.RegistryV2, FactDigest: sha256.Sum256(body), Sequences: sequences}
		key := evidenceArchiveKeyV2(id, height, fact.Hash)
		raw, e := json.Marshal(archive)
		if e != nil {
			return e
		}
		prior, e := tx.Get(key)
		if e != nil {
			return e
		}
		if prior != nil && !bytes.Equal(prior, raw) {
			return ErrState
		}
		if prior == nil {
			if e = tx.Put(key, raw); e != nil {
				return e
			}
		}
		if v.beforeCommit != nil {
			if e = v.beforeCommit(tx); e != nil {
				return e
			}
		}
		return put(tx, evidenceKeyV2(id), state)
	})
	if e != nil {
		return Progress{}, e
	}
	return Progress{Stream: id, NextHeight: state.NextHeight, Done: state.NextHeight > page.Tip.Height}, nil
}

// StageRewindV2 is coordinated with history/backfill/outbox invalidation. Raw
// archives survive and unknown/acknowledged messages keep their original IDs.
func StageRewindV2(tx *store.Tx, pages []registry.Page, next uint32) error {
	if tx == nil || len(pages) > 17 {
		return store.ErrConfig
	}
	for _, page := range pages {
		if page.V2 == nil {
			return ErrState
		}
		id, e := page.V2.ContentViewID()
		if e != nil {
			return e
		}
		raw, e := tx.Get(evidenceKeyV2(id))
		if e != nil {
			return e
		}
		if raw == nil {
			continue
		}
		var p evidenceProgressV2
		if e = decode(raw, &p); e != nil {
			return e
		}
		if p.Format != 2 || p.View != id {
			return ErrState
		}
		if next < p.Start.Height {
			if e = tx.Delete(evidenceKeyV2(id)); e != nil {
				return e
			}
			continue
		}
		keep := p.NextHeight
		if next < keep {
			keep = next
		}
		if keep > page.Tip.Height+1 {
			keep = page.Tip.Height + 1
		}
		p.NextHeight = keep
		p.LastHash = chainhash.Hash{}
		p.Target = page.Tip
		if keep > p.Start.Height {
			fact, e := backfill.ReadFactFrom(tx, page, keep-1)
			if e != nil {
				return e
			}
			p.LastHash = fact.Hash
		} else if keep > 0 {
			hashes, e := history.Selected(tx)
			if e != nil || int(keep) > len(hashes) {
				return ErrState
			}
			p.LastHash = hashes[keep-1]
		}
		if e = put(tx, evidenceKeyV2(id), p); e != nil {
			return e
		}
	}
	return nil
}

func evidenceItemsV2(fact scan.Result) ([]outbox.Item, error) {
	g := chaincfg.RegressionNetParams.GenesisHash
	header, e := outbox.HeaderItem(*g, fact.Height, fact.Hash, fact.Header)
	if e != nil {
		return nil, e
	}
	items := []outbox.Item{header}
	for _, proof := range fact.Evidence {
		body, e := json.Marshal(EvidenceWork{Genesis: *g, RuleVersion: 1, Evidence: proof})
		if e != nil {
			return nil, e
		}
		identity := append(bytes.Clone(g[:]), proof.BlockHash[:]...)
		identity = binary.BigEndian.AppendUint32(identity, proof.TxIndex)
		identity = append(identity, proof.TxID[:]...)
		items = append(items, outbox.Item{Kind: outbox.TxEvidence, Identity: identity, Payload: body})
	}
	return items, nil
}

// Audit is bounded by the admitted regtest prefix and streams one block at a
// time. A producer watermark alone cannot prove its referenced work survives.
func (v *V2Worker) audit(ctx context.Context, id [32]byte, page registry.Page, state evidenceProgressV2, revision uint64) error {
	return v.DB.View(func(r store.View) error {
		if r.Revision != revision {
			return store.ErrConflict
		}
		var last chainhash.Hash
		if page.Anchor.Height > 0 {
			var e error
			last, e = v.History.Hash(ctx, int64(page.Anchor.Height)-1)
			if e != nil {
				return e
			}
		}
		for height := page.Anchor.Height; height < state.NextHeight; height++ {
			if e := ctx.Err(); e != nil {
				return e
			}
			fact, e := backfill.ReadFactFrom(r, page, height)
			if e != nil {
				return e
			}
			if height > 0 && fact.Parent != last {
				return ErrState
			}
			last = fact.Hash
			raw, e := r.Get(evidenceArchiveKeyV2(id, height, fact.Hash))
			if e != nil {
				return e
			}
			var archive evidenceArchiveV2
			if e = decode(raw, &archive); e != nil {
				return e
			}
			body, e := json.Marshal(fact)
			if e != nil {
				return e
			}
			source, e := json.Marshal(fact.RegistryV2)
			if e != nil {
				return e
			}
			recorded, e := json.Marshal(archive.Source)
			if e != nil {
				return e
			}
			if archive.FactDigest != sha256.Sum256(body) || !bytes.Equal(source, recorded) {
				return ErrState
			}
			items, e := evidenceItemsV2(fact)
			if e != nil {
				return e
			}
			if len(items) != len(archive.Sequences) {
				return ErrState
			}
			for i, item := range items {
				seq, invalid, e := outbox.CheckWorkSequenceFrom(r, v.Account, item)
				if e != nil {
					return e
				}
				if invalid || seq != archive.Sequences[i] {
					return ErrState
				}
			}
		}
		if last != state.LastHash {
			return ErrState
		}
		return nil
	})
}
