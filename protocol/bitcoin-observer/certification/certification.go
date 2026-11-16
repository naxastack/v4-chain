// Package certification independently assembles canonical candidate streams
// over cached complete blocks. Assembled is NOT qualified, voted or credited.
package certification

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/backfill"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	canonical "github.com/dydxprotocol/v4-chain/protocol/bitcoin/observation"
	w "github.com/dydxprotocol/v4-chain/protocol/bitcoin/observation/wire"
)

var ErrState = errors.New("invalid or incomplete candidate stream")

type Worker struct {
	LegacyPage *registry.Page
	Target     *registry.Point
	// EvidenceOnly is the current node policy; legacy assembly is audit-only.
	EvidenceOnly             bool
	DB                       *store.Store
	History                  *history.History
	Chain, Account, Observer string
	HeaderBase               registry.Point
	RuleVersion, Epoch       uint64
}
type Progress struct {
	Stream     [32]byte
	NextHeight uint32
	Scope      [32]byte
	Done       bool
}
type job struct {
	Format        uint32
	FirstScope    []byte
	NextHeight    uint32
	LastHash      chainhash.Hash
	PreviousScope []byte
	Target        registry.Point
	Superseded    bool
}
type candidate struct {
	Scope, Manifest []byte
	Sequences       []uint64
}

// These are local transport envelopes, not SDK Proto definitions. D13 adapts
// them to the actual messages; only Scope/Manifest carry canonical wire bytes.
type HeaderWork = outbox.HeaderWork
type EvidenceWork struct {
	Genesis     chainhash.Hash
	RuleVersion uint64
	Evidence    scan.Evidence
}
type BatchWork struct{ Scope, Manifest []byte }
type ReportWork struct {
	ScopeID, ManifestDigest []byte
	Observer                string
	Epoch                   uint64
}

var activeKey = []byte("certification/v1/active")

// StageRewind cuts only the active candidate suffix. It retains immutable
// candidates and does not invent a qualified cursor. Returned scope IDs drive
// receipt invalidation in the SAME recovery transaction.
func StageRewind(tx *store.Tx, next uint32, oldSelected []chainhash.Hash, target registry.Point) (map[[32]byte]bool, error) {
	if target.Height >= history.MaxBlocks || len(target.Hash) != 32 || next > uint32(len(oldSelected)) {
		return nil, store.ErrConfig
	}
	invalid := make(map[[32]byte]bool)
	if tx == nil {
		return nil, store.ErrConfig
	}
	active, e := tx.Get(activeKey)
	if e != nil {
		return nil, e
	}
	if active == nil {
		return invalid, nil
	}
	if len(active) != 32 {
		return nil, ErrState
	}
	var id [32]byte
	copy(id[:], active)
	raw, e := tx.Get(jobKey(id))
	if e != nil {
		return nil, e
	}
	var state job
	if e = decode(raw, &state); e != nil {
		return nil, e
	}
	if state.Format != 1 || state.Superseded || state.NextHeight > uint32(len(oldSelected)) || digest("naxa/btc/phase1/scope/v1", state.FirstScope) != id {
		return nil, ErrState
	}
	var first w.ScopePayload
	if e = canonical.CheckCanonical(state.FirstScope, &first); e != nil {
		return nil, e
	}
	if first.ScanAnchor.Height != 0 || first.Block.Height != 0 || len(first.PreviousScopeId) != 0 {
		return nil, ErrState
	}
	keep := state.NextHeight
	if next < keep {
		keep = next
	}
	if keep > target.Height+1 {
		return nil, ErrState
	}
	for n := keep; n < state.NextHeight; n++ {
		b, e := tx.Get(candidateKey(id, n, oldSelected[n]))
		if e != nil {
			return nil, e
		}
		var c candidate
		if e = decode(b, &c); e != nil {
			return nil, e
		}
		var scope w.ScopePayload
		if e = canonical.CheckCanonical(c.Scope, &scope); e != nil {
			return nil, e
		}
		if scope.Block.Height != n || !bytes.Equal(scope.Block.Hash, oldSelected[n][:]) {
			return nil, ErrState
		}
		invalid[digest("naxa/btc/phase1/scope/v1", c.Scope)] = true
	}
	state.NextHeight = keep
	state.LastHash = chainhash.Hash{}
	state.PreviousScope = nil
	state.Target = target
	if keep > 0 {
		b, e := tx.Get(candidateKey(id, keep-1, oldSelected[keep-1]))
		if e != nil {
			return nil, e
		}
		var c candidate
		if e = decode(b, &c); e != nil {
			return nil, e
		}
		var scope w.ScopePayload
		if e = canonical.CheckCanonical(c.Scope, &scope); e != nil {
			return nil, e
		}
		if scope.Block.Height != keep-1 || !bytes.Equal(scope.Block.Hash, oldSelected[keep-1][:]) {
			return nil, ErrState
		}
		previous := digest("naxa/btc/phase1/scope/v1", c.Scope)
		state.PreviousScope = bytes.Clone(previous[:])
		state.LastHash = oldSelected[keep-1]
	}
	if e = put(tx, jobKey(id), state); e != nil {
		return nil, e
	}
	return invalid, nil
}

// InvalidatedBy interprets the existing local envelopes, not chain wire data.
// Unknown envelopes fail recovery rather than being assumed safe to reuse.
func InvalidatedBy(item outbox.Item, orphaned map[chainhash.Hash]bool, scopes map[[32]byte]bool) (bool, error) {
	switch item.Kind {
	case outbox.Header:
		var work HeaderWork
		if e := decode(item.Payload, &work); e != nil {
			return false, e
		}
		return orphaned[work.Hash], nil
	case outbox.TxEvidence:
		var work EvidenceWork
		if e := decode(item.Payload, &work); e != nil {
			return false, e
		}
		return orphaned[work.Evidence.BlockHash], nil
	case outbox.CoverageBatch:
		var work BatchWork
		if e := decode(item.Payload, &work); e != nil {
			return false, e
		}
		var scope w.ScopePayload
		if e := canonical.CheckCanonical(work.Scope, &scope); e != nil {
			return false, e
		}
		hash, e := chainhash.NewHash(scope.Block.Hash)
		if e != nil {
			return false, e
		}
		return orphaned[*hash] || scopes[digest("naxa/btc/phase1/scope/v1", work.Scope)], nil
	case outbox.ReportCoverage:
		var work ReportWork
		if e := decode(item.Payload, &work); e != nil {
			return false, e
		}
		if len(work.ScopeID) != 32 {
			return false, ErrState
		}
		var scope [32]byte
		copy(scope[:], work.ScopeID)
		return scopes[scope], nil
	case outbox.ReportHealth:
		var work outbox.HealthWork
		if e := decode(item.Payload, &work); e != nil {
			return false, e
		}
		if _, e := outbox.HealthItem(work); e != nil {
			return false, e
		}
		return orphaned[work.Hash], nil
	default:
		return false, ErrState
	}
}

func jobKey(id [32]byte) []byte { return []byte("certification/v1/job/" + hex.EncodeToString(id[:])) }
func candidateKey(id [32]byte, height uint32, hash chainhash.Hash) []byte {
	return []byte(fmt.Sprintf("certification/v1/candidate/%x/%010d/%s", id, height, hash))
}
func digest(domain string, body []byte) [32]byte {
	return sha256.Sum256(append(append([]byte(domain), 0), body...))
}
func decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return ErrState
	}
	if e := d.Decode(new(any)); e != io.EOF {
		return ErrState
	}
	return nil
}
func put(tx *store.Tx, key []byte, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return tx.Put(key, b)
}
func (v *Worker) scope(page registry.Page, height uint32, hash, parent chainhash.Hash, previous []byte) ([]byte, error) {
	return canonical.Canonical(&w.ScopePayload{NaxaChainId: v.Chain, BitcoinGenesis: page.Snapshot.Genesis, HeaderBase: &w.Position{Height: v.HeaderBase.Height, Hash: v.HeaderBase.Hash}, ScanAnchor: &w.Position{Height: page.Anchor.Height, Hash: page.Anchor.Hash}, ControlScriptDigest: page.Snapshot.ControlDigest, RegistryVersion: page.Snapshot.Version, RuleVersion: v.RuleVersion, ObserverEpoch: v.Epoch, Block: &w.Position{Height: height, Hash: hash[:]}, ParentHash: parent[:], PreviousScopeId: previous})
}

// Evidence-only work has no observer-epoch qualification. Preserve the active
// persisted identity when upgrading an existing database, rather than reviving
// a superseded epoch-zero job or restarting history on every naxa epoch.
func (v *Worker) evidenceEpoch(page registry.Page, revision uint64) (uint64, error) {
	var epoch uint64
	err := v.DB.View(func(r store.View) error {
		if r.Revision != revision {
			return store.ErrConflict
		}
		active, err := r.Get(activeKey)
		if err != nil || len(active) == 0 {
			return err
		}
		if len(active) != 32 {
			return ErrState
		}
		var id [32]byte
		copy(id[:], active)
		raw, err := r.Get(jobKey(id))
		if err != nil {
			return err
		}
		var saved job
		if err = decode(raw, &saved); err != nil {
			return err
		}
		if saved.Format != 1 || saved.Superseded || digest("naxa/btc/phase1/scope/v1", saved.FirstScope) != id {
			return ErrState
		}
		var first w.ScopePayload
		if err = canonical.CheckCanonical(saved.FirstScope, &first); err != nil {
			return err
		}
		pinned := *v
		pinned.Epoch = first.ObserverEpoch
		g := chaincfg.RegressionNetParams.GenesisHash
		expected, err := pinned.scope(page, 0, *g, chainhash.Hash{}, nil)
		if err != nil {
			return err
		}
		if bytes.Equal(expected, saved.FirstScope) {
			epoch = first.ObserverEpoch
		}
		return nil
	})
	return epoch, err
}

func (v *Worker) Step(ctx context.Context) (Progress, error) {
	g := chaincfg.RegressionNetParams.GenesisHash
	if v.DB == nil || !v.History.BoundTo(v.DB) || v.Chain == "" || v.Account == "" || len(v.Account) > 128 || v.Observer != v.Account || v.RuleVersion != 1 || v.HeaderBase.Height != 0 || !bytes.Equal(v.HeaderBase.Hash, g[:]) {
		return Progress{}, store.ErrConfig
	}
	if e := ctx.Err(); e != nil {
		return Progress{}, e
	}
	var revision uint64
	if e := v.DB.View(func(r store.View) error { revision = r.Revision; return safety.Check(r) }); e != nil {
		return Progress{}, e
	}
	var page registry.Page
	if v.LegacyPage != nil {
		if !v.EvidenceOnly {
			return Progress{}, store.ErrConfig
		}
		page = *v.LegacyPage
	} else {
		saved, err := registry.ReadSnapshot(v.DB, v.Chain)
		if err != nil {
			return Progress{}, err
		}
		page = saved.Page
	}
	if page.V2 != nil {
		return Progress{}, ErrState
	}
	if v.Target != nil {
		page.Tip = registry.Point{Height: v.Target.Height, Hash: bytes.Clone(v.Target.Hash)}
	}
	if page.Anchor.Height != 0 || !bytes.Equal(page.Anchor.Hash, g[:]) || page.Tip.Height >= history.MaxBlocks {
		return Progress{}, store.ErrConfig
	}
	if v.EvidenceOnly {
		epoch, err := v.evidenceEpoch(page, revision)
		if err != nil {
			return Progress{}, err
		}
		pinned := *v
		pinned.Epoch = epoch
		v = &pinned
	}
	first, e := v.scope(page, 0, *g, chainhash.Hash{}, nil)
	if e != nil {
		return Progress{}, e
	}
	stream := digest("naxa/btc/phase1/scope/v1", first)
	state := job{Format: 1, FirstScope: first, Target: page.Tip}
	var active []byte
	e = v.DB.View(func(r store.View) error {
		if r.Revision != revision {
			return store.ErrConflict
		}
		var e error
		active, e = r.Get(activeKey)
		if e != nil {
			return e
		}
		if len(active) != 0 && len(active) != 32 {
			return ErrState
		}
		raw, e := r.Get(jobKey(stream))
		if e != nil {
			return e
		}
		if raw != nil {
			if e = decode(raw, &state); e != nil {
				return e
			}
		}
		if state.Format != 1 || !bytes.Equal(state.FirstScope, first) || state.Superseded || state.NextHeight > page.Tip.Height+1 {
			return ErrState
		}
		return nil
	})
	if e != nil {
		return Progress{}, e
	}
	// Audit saved candidate ancestry outside the DB callback; the final revision
	// compare serializes all history/registry/queue changes with the commit.
	var previous []byte
	var last chainhash.Hash
	for n := uint32(0); n < state.NextHeight; n++ {
		if e = ctx.Err(); e != nil {
			return Progress{}, e
		}
		hash, e := v.History.Hash(ctx, int64(n))
		if e != nil {
			return Progress{}, e
		}
		var c candidate
		e = v.DB.View(func(r store.View) error {
			b, e := r.Get(candidateKey(stream, n, hash))
			if e != nil {
				return e
			}
			return decode(b, &c)
		})
		if e != nil {
			return Progress{}, history.ErrReorg
		}
		want, e := v.scope(page, n, hash, last, previous)
		if e != nil {
			return Progress{}, e
		}
		if !bytes.Equal(want, c.Scope) {
			return Progress{}, ErrState
		}
		var manifest w.ManifestPayload
		if e = canonical.CheckCanonical(c.Manifest, &manifest); e != nil {
			return Progress{}, e
		}
		scopeID := digest("naxa/btc/phase1/scope/v1", c.Scope)
		if !bytes.Equal(manifest.ScopeId, scopeID[:]) {
			return Progress{}, ErrState
		}
		previous = bytes.Clone(scopeID[:])
		last = hash
	}
	if !bytes.Equal(previous, state.PreviousScope) || state.LastHash != last {
		return Progress{}, ErrState
	}
	resultProgress := Progress{Stream: stream, NextHeight: state.NextHeight, Done: state.NextHeight > page.Tip.Height}
	if len(previous) == 32 {
		copy(resultProgress.Scope[:], previous)
	}
	target, e := v.History.Hash(ctx, int64(page.Tip.Height))
	if e != nil {
		return Progress{}, e
	}
	if !bytes.Equal(target[:], page.Tip.Hash) {
		return Progress{}, history.ErrReorg
	}
	if resultProgress.Done {
		return resultProgress, nil
	}
	fact, e := backfill.ReadFact(v.DB, page, state.NextHeight)
	if e != nil {
		return Progress{}, e
	}
	index, e := registry.NewIndex(v.Chain, page)
	if e != nil {
		return Progress{}, e
	}
	var parent *chainhash.Hash
	if state.NextHeight > 0 {
		parent = &last
	}
	independent, e := scan.Read(ctx, v.History, index, scan.DefaultConfig(), int64(state.NextHeight), parent)
	if e != nil {
		return Progress{}, e
	}
	if !backfill.SameFacts(fact, *independent) {
		return Progress{}, ErrState
	}
	scope, e := v.scope(page, state.NextHeight, fact.Hash, fact.Parent, state.PreviousScope)
	if e != nil {
		return Progress{}, e
	}
	scopeID := digest("naxa/btc/phase1/scope/v1", scope)
	manifest := &w.ManifestPayload{ScopeId: scopeID[:]}
	for _, event := range fact.Events {
		manifest.Events = append(manifest.Events, &w.ObservedEvent{Evidence: &w.EvidenceRef{BlockHash: fact.Hash[:], TxIndex: event.TxIndex, Txid: event.TxID[:]}, Kind: uint32(event.Kind), IoIndex: event.IOIndex})
	}
	manifestBytes, e := canonical.Canonical(manifest)
	if e != nil {
		return Progress{}, e
	}
	manifestID := digest("naxa/btc/phase1/manifest/v1", manifestBytes)
	items := make([]outbox.Item, 0, len(fact.Evidence)*2+3)
	headerItem := func(height int64, hash chainhash.Hash, header []byte) error {
		item, e := outbox.HeaderItem(*g, height, hash, header)
		if e != nil {
			return e
		}
		items = append(items, item)
		return nil
	}
	if e = headerItem(fact.Height, fact.Hash, fact.Header); e != nil {
		return Progress{}, e
	}
	for _, proof := range fact.Evidence {
		if e = headerItem(proof.Height, proof.BlockHash, proof.Header); e != nil {
			return Progress{}, e
		}
		body, e := json.Marshal(EvidenceWork{Genesis: *g, RuleVersion: v.RuleVersion, Evidence: proof})
		if e != nil {
			return Progress{}, e
		}
		identity := append(bytes.Clone(g[:]), proof.BlockHash[:]...)
		identity = binary.BigEndian.AppendUint32(identity, proof.TxIndex)
		identity = append(identity, proof.TxID[:]...)
		items = append(items, outbox.Item{Kind: outbox.TxEvidence, Identity: identity, Payload: body})
	}
	batch, e := json.Marshal(BatchWork{Scope: scope, Manifest: manifestBytes})
	if e != nil {
		return Progress{}, e
	}
	items = append(items, outbox.Item{Kind: outbox.CoverageBatch, Identity: append(bytes.Clone(scopeID[:]), manifestID[:]...), Payload: batch, Domain: bytes.Clone(stream[:])})
	report, e := json.Marshal(ReportWork{ScopeID: scopeID[:], ManifestDigest: manifestID[:], Observer: v.Observer, Epoch: v.Epoch})
	if e != nil {
		return Progress{}, e
	}
	items = append(items, outbox.Item{Kind: outbox.ReportCoverage, Identity: append(bytes.Clone(scopeID[:]), []byte(v.Observer)...), Payload: report, Domain: bytes.Clone(stream[:])})
	height := state.NextHeight
	state.NextHeight++
	state.LastHash = fact.Hash
	state.PreviousScope = bytes.Clone(scopeID[:])
	state.Target = page.Tip
	_, e = v.DB.Update(revision, func(tx *store.Tx) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		if len(active) > 0 && !bytes.Equal(active, stream[:]) {
			var oldID [32]byte
			copy(oldID[:], active)
			body, e := tx.Get(jobKey(oldID))
			if e != nil {
				return e
			}
			var old job
			if e = decode(body, &old); e != nil {
				return e
			}
			old.Superseded = true
			if e = put(tx, jobKey(oldID), old); e != nil {
				return e
			}
			if e = outbox.Supersede(tx, v.Account, active); e != nil {
				return e
			}
		}
		if v.EvidenceOnly {
			current := items[:0]
			for _, item := range items {
				if item.Kind == outbox.Header || item.Kind == outbox.TxEvidence {
					current = append(current, item)
				}
			}
			items = current
		}
		sequences, e := outbox.Stage(tx, v.Account, items)
		if e != nil {
			return e
		}
		if e = put(tx, candidateKey(stream, height, fact.Hash), candidate{Scope: scope, Manifest: manifestBytes, Sequences: sequences}); e != nil {
			return e
		}
		if e = put(tx, jobKey(stream), state); e != nil {
			return e
		}
		return tx.Put(activeKey, stream[:])
	})
	if e != nil {
		return Progress{}, e
	}
	return Progress{Stream: stream, NextHeight: state.NextHeight, Scope: scopeID, Done: state.NextHeight > page.Tip.Height}, nil
}

// RetireLegacyWork preserves the final original watermark/job for audit while
// removing the active legacy pointer after migrated evidence work finishes.
func RetireLegacyWork(tx *store.Tx) error {
	raw, e := tx.Get(activeKey)
	if e != nil || raw == nil {
		return e
	}
	if len(raw) != 32 {
		return ErrState
	}
	var id [32]byte
	copy(id[:], raw)
	body, e := tx.Get(jobKey(id))
	if e != nil {
		return e
	}
	var state job
	if e = decode(body, &state); e != nil {
		return e
	}
	if state.Format != 1 || digest("naxa/btc/phase1/scope/v1", state.FirstScope) != id {
		return ErrState
	}
	state.Superseded = true
	if e = put(tx, jobKey(id), state); e != nil {
		return e
	}
	return tx.Delete(activeKey)
}
