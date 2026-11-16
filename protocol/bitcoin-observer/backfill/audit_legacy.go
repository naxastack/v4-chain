package backfill

import (
	"bytes"
	"context"
	"errors"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
)

// ReadArchivedFactFrom checks immutable provenance/digest for offline audits.
// Unlike ReadFactFrom it grants no current healthy/selected-chain qualification.
func ReadArchivedFactFrom(r getter, page registry.Page, height uint32) (scan.Result, error) {
	fact, e := readFact(r, taskID(page), height)
	if e != nil {
		return fact, e
	}
	if !samePageFact(fact, page) {
		return fact, ErrState
	}
	return fact, nil
}
func AuditLegacyFrom(ctx context.Context, r getter, page registry.Page) error {
	if page.V2 != nil {
		return ErrState
	}
	id := taskID(page)
	raw, e := r.Get(stateKey(id))
	if e != nil {
		return e
	}
	jobs, e := r.Get(jobsKey(id))
	if e != nil {
		return e
	}
	if raw == nil {
		if jobs != nil {
			return ErrState
		}
		return nil
	}
	var p Progress
	if e = decode(raw, &p); e != nil {
		return e
	}
	if e = validate(p, id, page.Anchor.Height); e != nil {
		return e
	}
	if p.State == "CoverageUnknown" && !errors.Is(safety.Check(r), safety.ErrRequired) {
		return ErrState
	}
	selected, e := history.Selected(r)
	if e != nil {
		return e
	}
	if int(p.NextHeight) > len(selected) {
		return ErrState
	}
	var last chainhash.Hash
	for n := page.Anchor.Height; n < p.NextHeight; n++ {
		if e = ctx.Err(); e != nil {
			return e
		}
		fact, e := ReadArchivedFactFrom(r, page, n)
		if e != nil {
			return e
		}
		if fact.Hash != selected[n] || n == page.Anchor.Height && !bytes.Equal(fact.Hash[:], page.Anchor.Hash) || n > page.Anchor.Height && fact.Parent != last {
			return ErrState
		}
		last = fact.Hash
	}
	if last != p.LastHash {
		return ErrState
	}
	var addressJobs []addressProgress
	if e = decode(jobs, &addressJobs); e != nil {
		return e
	}
	if len(addressJobs) != len(page.Addresses) {
		return ErrState
	}
	for i, j := range addressJobs {
		if j.RegistrationID != page.Addresses[i].ID || j.Progress != p {
			return ErrState
		}
	}
	return nil
}
