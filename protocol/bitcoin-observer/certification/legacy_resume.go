package certification

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/backfill"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	canonical "github.com/dydxprotocol/v4-chain/protocol/bitcoin/observation"
	w "github.com/dydxprotocol/v4-chain/protocol/bitcoin/observation/wire"
)

type LegacyResume struct {
	Version        uint64
	Controls       []byte
	Anchor, Target registry.Point
	NextHeight     uint32
}

func LegacyResumeFrom(r interface{ Get([]byte) ([]byte, error) }, chain string) (*LegacyResume, error) {
	raw, e := r.Get(activeKey)
	if e != nil || raw == nil {
		return nil, e
	}
	if len(raw) != 32 {
		return nil, ErrState
	}
	var id [32]byte
	copy(id[:], raw)
	body, e := r.Get(jobKey(id))
	if e != nil {
		return nil, e
	}
	var state job
	if e = decode(body, &state); e != nil {
		return nil, e
	}
	if state.Format != 1 || state.Superseded || digest("naxa/btc/phase1/scope/v1", state.FirstScope) != id {
		return nil, ErrState
	}
	var first w.ScopePayload
	if e = canonical.CheckCanonical(state.FirstScope, &first); e != nil {
		return nil, e
	}
	g := chaincfg.RegressionNetParams.GenesisHash
	if first.NaxaChainId != chain || !bytes.Equal(first.BitcoinGenesis, g[:]) || first.ScanAnchor == nil || first.ScanAnchor.Height != 0 || !bytes.Equal(first.ScanAnchor.Hash, g[:]) || first.RegistryVersion == 0 || first.RuleVersion != 1 || len(state.Target.Hash) != 32 || state.Target.Height > 4096 || state.NextHeight > state.Target.Height+1 {
		return nil, ErrState
	}
	return &LegacyResume{Version: first.RegistryVersion, Controls: bytes.Clone(first.ControlScriptDigest), Anchor: registry.Point{Height: first.ScanAnchor.Height, Hash: bytes.Clone(first.ScanAnchor.Hash)}, Target: state.Target, NextHeight: state.NextHeight}, nil
}

// AuditLegacy validates the active candidate chain without advancing or sending.
// It delegates the same canonical scope rules used by the historical worker.
func AuditLegacy(ctx context.Context, db *store.Store, chain, account string, page registry.Page) error {
	return db.View(func(r store.View) error {
		resume, e := LegacyResumeFrom(r, chain)
		if e != nil || resume == nil {
			return e
		}
		if resume.Version != page.Snapshot.Version || !bytes.Equal(resume.Controls, page.Snapshot.ControlDigest) || !sameAnchor(resume.Anchor, page.Anchor) {
			return ErrState
		}
		raw, e := r.Get(activeKey)
		if e != nil {
			return e
		}
		var id [32]byte
		copy(id[:], raw)
		body, e := r.Get(jobKey(id))
		if e != nil {
			return e
		}
		var state job
		if e = decode(body, &state); e != nil {
			return e
		}
		var first w.ScopePayload
		if e = canonical.CheckCanonical(state.FirstScope, &first); e != nil {
			return e
		}
		if first.HeaderBase == nil {
			return ErrState
		}
		worker := Worker{Chain: chain, Account: account, Observer: account, HeaderBase: registry.Point{Height: first.HeaderBase.Height, Hash: first.HeaderBase.Hash}, RuleVersion: first.RuleVersion, Epoch: first.ObserverEpoch}
		selected, e := history.Selected(r)
		if e != nil {
			return e
		}
		if int(state.NextHeight) > len(selected) {
			return ErrState
		}
		var previous []byte
		var last chainhash.Hash
		for height := uint32(0); height < state.NextHeight; height++ {
			if e = ctx.Err(); e != nil {
				return e
			}
			fact, e := backfill.ReadArchivedFactFrom(r, page, height)
			if e != nil {
				return e
			}
			if fact.Hash != selected[height] || height > 0 && fact.Parent != last {
				return ErrState
			}
			scope, e := worker.scope(page, height, fact.Hash, last, previous)
			if e != nil {
				return e
			}
			key := candidateKey(id, height, fact.Hash)
			raw, e := r.Get(key)
			if e != nil {
				return e
			}
			var c candidate
			if e = decode(raw, &c); e != nil {
				return e
			}
			if !bytes.Equal(scope, c.Scope) {
				return ErrState
			}
			scopeID := digest("naxa/btc/phase1/scope/v1", scope)
			manifest := &w.ManifestPayload{ScopeId: scopeID[:]}
			for _, event := range fact.Events {
				manifest.Events = append(manifest.Events, &w.ObservedEvent{Evidence: &w.EvidenceRef{BlockHash: fact.Hash[:], TxIndex: event.TxIndex, Txid: event.TxID[:]}, Kind: uint32(event.Kind), IoIndex: event.IOIndex})
			}
			encoded, e := canonical.Canonical(manifest)
			if e != nil {
				return e
			}
			if !bytes.Equal(encoded, c.Manifest) {
				return ErrState
			}
			items, e := evidenceItemsV2(fact)
			if e != nil {
				return e
			}
			if len(c.Sequences) == len(items)+2 {
				manifestID := digest("naxa/btc/phase1/manifest/v1", encoded)
				batch, e := json.Marshal(BatchWork{Scope: scope, Manifest: encoded})
				if e != nil {
					return e
				}
				report, e := json.Marshal(ReportWork{ScopeID: scopeID[:], ManifestDigest: manifestID[:], Observer: account, Epoch: first.ObserverEpoch})
				if e != nil {
					return e
				}
				items = append(items, outbox.Item{Kind: outbox.CoverageBatch, Identity: append(bytes.Clone(scopeID[:]), manifestID[:]...), Payload: batch, Domain: bytes.Clone(id[:])}, outbox.Item{Kind: outbox.ReportCoverage, Identity: append(bytes.Clone(scopeID[:]), []byte(account)...), Payload: report, Domain: bytes.Clone(id[:])})
			}
			if len(items) != len(c.Sequences) {
				return ErrState
			}
			for i, item := range items {
				seq, _, e := outbox.CheckWorkSequenceFrom(r, account, item)
				if e != nil {
					return e
				}
				if seq != c.Sequences[i] {
					return ErrState
				}
			}
			previous = bytes.Clone(scopeID[:])
			last = fact.Hash
		}
		if last != state.LastHash || !bytes.Equal(previous, state.PreviousScope) {
			return ErrState
		}
		return nil
	})
}

func sameAnchor(a, b registry.Point) bool { return a.Height == b.Height && bytes.Equal(a.Hash, b.Hash) }
