// Package backfill advances address facts over complete durable history.
// Neither an address cursor nor cached facts confer chain qualification/credit.
package backfill

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	observedfacts "github.com/dydxprotocol/v4-chain/bitcoin-observer/facts"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

var ErrState = errors.New("incomplete or inconsistent address backfill state")

type Worker struct {
	RegistryReader registry.RegistryScriptReader
	// LegacyPage is a bounded, genuine migrated v1 view, never a v2 projection.
	LegacyPage *registry.Page
	// Target is a separately verified current-fork work target, not a rewrite
	// of the pinned registry reference or a credit qualification.
	Target  *registry.Point
	DB      *store.Store
	History *history.History
	Chain   string
}

// Snapshot is a local address-job identity, NOT a V or exact-S wire digest. It
// binds version, fixed controls and permanent owners, not query height or tip.
type Progress struct {
	StartHeight           uint32
	StartHash             chainhash.Hash
	Snapshot              [32]byte
	NextHeight            uint32
	LastHash              chainhash.Hash
	AnchorProcessed, Done bool
	TargetHeight          uint32
	TargetHash            chainhash.Hash
	State                 string
}
type addressProgress struct {
	RegistrationID uint64
	Progress       Progress
}
type assemblyTask struct {
	FactKey    []byte
	FactDigest [32]byte
	Snapshot   [32]byte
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
func stateKey(id [32]byte) []byte {
	return []byte("scan/v2/" + hex.EncodeToString(id[:]) + "/progress")
}
func factKey(id [32]byte, height uint32, hash chainhash.Hash) []byte {
	return []byte(fmt.Sprintf("scan/v2/%x/fact/%010d/%s", id, height, hash))
}
func jobsKey(id [32]byte) []byte { return []byte(fmt.Sprintf("scan/v2/%x/address-progress", id)) }
func assemblyKey(id [32]byte, height uint32) []byte {
	return []byte(fmt.Sprintf("assembly/v2/%x/current/%010d", id, height))
}
func assemblyArchiveKey(id [32]byte, height uint32, hash chainhash.Hash) []byte {
	return []byte(fmt.Sprintf("assembly/v2/%x/archive/%010d/%s", id, height, hash))
}

type getter interface{ Get([]byte) ([]byte, error) }

func taskID(p registry.Page) [32]byte {
	if p.V2 != nil {
		id, _ := p.V2.ContentViewID()
		return id
	}
	// Status changes cannot change permanent ownership or turn old facts into
	// funding authority. Current activation/qualification is rechecked on chain.
	owners := make([]registry.Address, len(p.Addresses))
	copy(owners, p.Addresses)
	for n := range owners {
		owners[n].Status = ""
	}
	domain := struct {
		Chain, Network    string
		Genesis, Controls []byte
		Version           uint64
		Anchor            registry.Point
		Owners            []registry.Address
	}{p.Snapshot.ChainID, p.Snapshot.Network, p.Snapshot.Genesis, p.Snapshot.ControlDigest, p.Snapshot.Version, p.Anchor, owners}
	body, _ := json.Marshal(domain)
	return sha256.Sum256(body)
}
func samePageFact(fact scan.Result, page registry.Page) bool {
	if page.V2 == nil {
		return fact.RegistryV2 == nil && sameRegistry(fact.Registry, page.Snapshot)
	}
	if fact.RegistryV2 == nil || fact.Registry.ChainID != "" {
		return false
	}
	a, e := page.V2.ContentViewID()
	if e != nil {
		return false
	}
	b, e := fact.RegistryV2.ContentViewID()
	return e == nil && a == b
}
func sameRegistry(a, b registry.Ref) bool {
	return a.ChainID == b.ChainID && a.Network == b.Network && a.Version == b.Version && bytes.Equal(a.Genesis, b.Genesis) && bytes.Equal(a.ControlDigest, b.ControlDigest)
}

// SameFacts permits reuse across query-S refreshes of the same immutable
// registry domain. The original Ref stays in storage; the caller must still
// independently decode current complete blocks, never copy old votes.
func SameFacts(a, b scan.Result) bool {
	if !sameRegistry(a.Registry, b.Registry) {
		return false
	}
	a.Registry = registry.Ref{}
	a.RegistryV2 = nil
	b.Registry = registry.Ref{}
	b.RegistryV2 = nil
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}
func readFact(r getter, id [32]byte, height uint32) (scan.Result, error) {
	var result scan.Result
	taskBytes, e := r.Get(assemblyKey(id, height))
	if e != nil {
		return result, e
	}
	var task assemblyTask
	if e = decode(taskBytes, &task); e != nil {
		return result, e
	}
	raw, e := r.Get(task.FactKey)
	if e != nil {
		return result, e
	}
	if e = decode(raw, &result); e != nil {
		return result, e
	}
	if task.Snapshot != id || result.Height != int64(height) || task.FactDigest != sha256.Sum256(raw) || !bytes.Equal(task.FactKey, factKey(id, height, result.Hash)) {
		return result, ErrState
	}
	archived, e := r.Get(assemblyArchiveKey(id, height, result.Hash))
	if e != nil {
		return result, e
	}
	if !bytes.Equal(archived, taskBytes) {
		return result, ErrState
	}
	return result, nil
}

// ReadFact returns source facts, not a current-chain authorization. Provenance
// may be an earlier S of the same registry version; it is not rewritten.
func ReadFact(db *store.Store, page registry.Page, height uint32) (scan.Result, error) {
	var result scan.Result
	if db == nil {
		return result, store.ErrConfig
	}
	e := db.View(func(v store.View) error { var e error; result, e = ReadFactFrom(v, page, height); return e })
	return result, e
}

// ReadFactFrom permits coordinated recovery within the existing Store callback;
// it must never reopen the same Store while its transaction is held.
func ReadFactFrom(r getter, page registry.Page, height uint32) (scan.Result, error) {
	var result scan.Result
	id := taskID(page)
	raw, e := r.Get(stateKey(id))
	if e != nil {
		return result, e
	}
	var p Progress
	if e = decode(raw, &p); e != nil {
		return result, e
	}
	if p.State == "CoverageUnknown" {
		return result, safety.ErrRequired
	}
	if p.Snapshot != id || !p.AnchorProcessed || height < page.Anchor.Height || height >= p.NextHeight || height > page.Tip.Height {
		return result, ErrState
	}
	result, e = readFact(r, id, height)
	if e != nil {
		return result, e
	}
	if !samePageFact(result, page) {
		return result, ErrState
	}
	return result, nil
}

func validate(p Progress, id [32]byte, anchor uint32) error {
	if p.State != "Pending" && p.State != "Running" && p.State != "Covered" && p.State != "CoverageUnknown" {
		return ErrState
	}
	if p.Snapshot != id || p.TargetHeight < anchor || p.TargetHeight >= history.MaxBlocks || p.NextHeight < anchor || p.NextHeight > p.TargetHeight+1 || p.AnchorProcessed != (p.NextHeight > anchor) || p.Done != (p.AnchorProcessed && p.NextHeight == p.TargetHeight+1) || (!p.AnchorProcessed && p.LastHash != (chainhash.Hash{})) {
		return ErrState
	}
	return nil
}
func putProgress(tx *store.Tx, page registry.Page, p Progress) error {
	if page.V2 != nil {
		body, e := json.Marshal(p)
		if e != nil {
			return e
		}
		return tx.Put(stateKey(p.Snapshot), body)
	}
	jobs := make([]addressProgress, len(page.Addresses))
	for n, a := range page.Addresses {
		jobs[n] = addressProgress{RegistrationID: a.ID, Progress: p}
	}
	body, e := json.Marshal(jobs)
	if e != nil {
		return e
	}
	if e = tx.Put(jobsKey(p.Snapshot), body); e != nil {
		return e
	}
	body, e = json.Marshal(p)
	if e != nil {
		return e
	}
	return tx.Put(stateKey(p.Snapshot), body)
}
func progressState(p Progress) string {
	if p.Done {
		return "Covered"
	}
	if p.AnchorProcessed {
		return "Running"
	}
	return "Pending"
}

// StageUnknown records an explicit address recovery status without discarding
// historical facts/cursors or pretending that local recovery can unpause funds.
func StageUnknown(tx *store.Tx, page registry.Page) error {
	id := taskID(page)
	raw, e := tx.Get(stateKey(id))
	if e != nil {
		return e
	}
	p := Progress{StartHeight: page.Anchor.Height, StartHash: pointHash(page.Anchor), Snapshot: id, NextHeight: page.Anchor.Height, TargetHeight: page.Tip.Height}
	copy(p.TargetHash[:], page.Tip.Hash)
	if raw != nil {
		if e = decode(raw, &p); e != nil {
			return e
		}
	}
	p.State = "CoverageUnknown"
	return putProgress(tx, page, p)
}

// StageRewind is called only by a coordinated reorg transaction together with
// history/qualification/outbox invalidation. All raw facts and tasks survive.
func StageRewind(tx *store.Tx, page registry.Page, next uint32) error {
	if tx == nil {
		return store.ErrConfig
	}
	id := taskID(page)
	raw, e := tx.Get(stateKey(id))
	if e != nil || raw == nil {
		return e
	}
	var p Progress
	if e = decode(raw, &p); e != nil {
		return e
	}
	if page.V2 != nil {
		page.Anchor = registry.Point{Height: p.StartHeight, Hash: append([]byte(nil), p.StartHash[:]...)}
		if next < page.Anchor.Height {
			return tx.Delete(stateKey(id))
		}
	}
	if e = validate(p, id, page.Anchor.Height); e != nil {
		return e
	}
	if p.State == "CoverageUnknown" {
		return safety.ErrRequired
	}
	if next < page.Anchor.Height {
		return ErrState
	}
	keep := p.NextHeight
	if next < keep {
		keep = next
	}
	if keep > page.Tip.Height+1 {
		return ErrState
	}
	for n := keep; n < p.NextHeight; n++ {
		if e = tx.Delete(assemblyKey(id, n)); e != nil {
			return e
		}
	}
	p.NextHeight = keep
	p.AnchorProcessed = keep > page.Anchor.Height
	p.LastHash = chainhash.Hash{}
	if p.AnchorProcessed {
		fact, e := readFact(tx, id, keep-1)
		if e != nil {
			return e
		}
		p.LastHash = fact.Hash
	}
	p.TargetHeight = page.Tip.Height
	copy(p.TargetHash[:], page.Tip.Hash)
	p.Done = p.AnchorProcessed && keep == p.TargetHeight+1
	p.State = progressState(p)
	return putProgress(tx, page, p)
}

// Step completes one shared full-control block. Full facts, immutable pending
// assembly work, current task references and all address cursors are one batch.
func (w *Worker) Step(ctx context.Context) (Progress, error) {
	if w.DB == nil || !w.History.BoundTo(w.DB) || w.Chain == "" || w.RegistryReader != nil && w.LegacyPage != nil {
		return Progress{}, store.ErrConfig
	}
	if e := ctx.Err(); e != nil {
		return Progress{}, e
	}
	var revision uint64
	if e := w.DB.View(func(v store.View) error { revision = v.Revision; return safety.Check(v) }); e != nil {
		return Progress{}, e
	}
	var page registry.Page
	var e error
	if w.RegistryReader != nil {
		ref := w.RegistryReader.Ref()
		if _, e = ref.ContentViewID(); e != nil || ref.Manifest.ChainID != w.Chain || ref.Manifest.Paused {
			return Progress{}, ErrState
		}
		page = registry.PageFromV2(ref)
		if w.Target != nil {
			page.Tip = registry.Point{Height: w.Target.Height, Hash: bytes.Clone(w.Target.Hash)}
		}
	} else {
		if w.LegacyPage != nil {
			page = *w.LegacyPage
		} else {
			saved, err := registry.ReadSnapshot(w.DB, w.Chain)
			if err != nil {
				return Progress{}, err
			}
			page = saved.Page
		}
		if page.V2 != nil {
			return Progress{}, ErrState
		}
	}
	if w.Target != nil {
		page.Tip = registry.Point{Height: w.Target.Height, Hash: bytes.Clone(w.Target.Hash)}
	}
	if page.Tip.Height >= history.MaxBlocks {
		return Progress{}, store.ErrBudget
	}
	id := taskID(page)
	p := Progress{StartHeight: page.Anchor.Height, StartHash: pointHash(page.Anchor), Snapshot: id, NextHeight: page.Anchor.Height, TargetHeight: page.Tip.Height, State: "Pending"}
	copy(p.TargetHash[:], page.Tip.Hash)
	e = w.DB.View(func(v store.View) error {
		if v.Revision != revision {
			return store.ErrConflict
		}
		raw, e := v.Get(stateKey(id))
		if e != nil || raw == nil {
			return e
		}
		if e = decode(raw, &p); e != nil {
			return e
		}
		if p.State == "CoverageUnknown" {
			return safety.ErrRequired
		}
		if p.Snapshot != id || p.StartHash == (chainhash.Hash{}) {
			return ErrState
		}
		if err := validate(p, id, p.StartHeight); err != nil {
			return err
		}
		if p.StartHeight != page.Anchor.Height || p.StartHash != pointHash(page.Anchor) {
			if page.Anchor.Height > p.StartHeight {
				return ErrState
			}
			p = Progress{StartHeight: page.Anchor.Height, StartHash: pointHash(page.Anchor), Snapshot: id, NextHeight: page.Anchor.Height, TargetHeight: page.Tip.Height, State: "Pending"}
			copy(p.TargetHash[:], page.Tip.Hash)
		}

		if e = validate(p, id, page.Anchor.Height); e != nil {
			return e
		}
		var last chainhash.Hash
		for n := page.Anchor.Height; n < p.NextHeight; n++ {
			if e = ctx.Err(); e != nil {
				return e
			}
			fact, e := readFact(v, id, n)
			if e != nil {
				return e
			}
			if !samePageFact(fact, page) || (n == page.Anchor.Height && !bytes.Equal(fact.Hash[:], page.Anchor.Hash)) || (n > page.Anchor.Height && fact.Parent != last) {
				return ErrState
			}
			last = fact.Hash
		}
		if last != p.LastHash {
			return ErrState
		}
		if page.V2 != nil {
			return nil
		}
		raw, e = v.Get(jobsKey(id))
		if e != nil {
			return e
		}
		var jobs []addressProgress
		if e = decode(raw, &jobs); e != nil {
			return e
		}
		if len(jobs) != len(page.Addresses) {
			return ErrState
		}
		for n, j := range jobs {
			if j.RegistrationID != page.Addresses[n].ID || j.Progress != p {
				return ErrState
			}
		}
		return nil
	})
	if e != nil {
		return Progress{}, e
	}
	if p.AnchorProcessed {
		last, e := w.History.Hash(ctx, int64(p.NextHeight)-1)
		if e != nil {
			return Progress{}, e
		}
		if last != p.LastHash {
			return Progress{}, history.ErrReorg
		}
	}
	if p.TargetHeight > page.Tip.Height || (p.TargetHeight == page.Tip.Height && !bytes.Equal(p.TargetHash[:], page.Tip.Hash)) {
		return Progress{}, history.ErrReorg
	}
	target, e := w.History.Hash(ctx, int64(page.Tip.Height))
	if e != nil {
		return Progress{}, e
	}
	if !bytes.Equal(target[:], page.Tip.Hash) {
		return Progress{}, history.ErrReorg
	}
	p.TargetHeight = page.Tip.Height
	p.TargetHash = target
	p.Done = p.AnchorProcessed && p.NextHeight == p.TargetHeight+1
	p.State = progressState(p)
	if p.Done {
		return p, nil
	}

	var parent *chainhash.Hash
	if p.NextHeight > 0 {
		hash, e := w.History.Hash(ctx, int64(p.NextHeight)-1)
		if e != nil {
			return Progress{}, e
		}
		parent = &hash
	}
	var result *scan.Result
	if w.RegistryReader != nil {
		result, e = scan.ReadV2(ctx, w.History, w.RegistryReader, scan.DefaultConfig(), int64(p.NextHeight), parent)
	} else {
		index, err := registry.NewIndex(w.Chain, page)
		if err != nil {
			return Progress{}, err
		}
		result, e = scan.Read(ctx, w.History, index, scan.DefaultConfig(), int64(p.NextHeight), parent)
	}
	if e != nil {
		return Progress{}, e
	}
	if p.NextHeight == page.Anchor.Height && !bytes.Equal(result.Hash[:], page.Anchor.Hash) {
		return Progress{}, ErrState
	}
	facts, e := json.Marshal(result)
	if e != nil {
		return Progress{}, e
	}
	height := p.NextHeight
	key := factKey(id, height, result.Hash)
	p.NextHeight++
	p.LastHash = result.Hash
	p.AnchorProcessed = true
	p.Done = p.NextHeight == p.TargetHeight+1
	p.State = progressState(p)
	_, e = w.DB.Update(revision, func(tx *store.Tx) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		old, e := tx.Get(key)
		if e != nil {
			return e
		}
		if e = observedfacts.Stage(tx, result); e != nil {
			return e
		}
		if old != nil {
			var prior scan.Result
			if e = decode(old, &prior); e != nil {
				return e
			}
			if !SameFacts(prior, *result) {
				return ErrState
			}
			facts = old
		} else if e = tx.Put(key, facts); e != nil {
			return e
		}
		taskBody, e := json.Marshal(assemblyTask{FactKey: key, FactDigest: sha256.Sum256(facts), Snapshot: id})
		if e != nil {
			return e
		}
		archive := assemblyArchiveKey(id, height, result.Hash)
		prior, e := tx.Get(archive)
		if e != nil {
			return e
		}
		if prior != nil && !bytes.Equal(prior, taskBody) {
			return ErrState
		}
		if prior == nil {
			if e = tx.Put(archive, taskBody); e != nil {
				return e
			}
		}
		if e = tx.Put(assemblyKey(id, height), taskBody); e != nil {
			return e
		}
		return putProgress(tx, page, p)
	})
	if e != nil {
		return Progress{}, e
	}
	return p, nil
}

func pointHash(p registry.Point) (h chainhash.Hash) { copy(h[:], p.Hash); return }
