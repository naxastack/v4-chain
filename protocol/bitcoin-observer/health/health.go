// Package health stages conservative, kind-specific heartbeat work. It does
// not grant chain health, qualify coverage, sign transactions or issue assets.
package health

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/history"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

var ErrNotReady = errors.New("fresh P2P selection, complete local prefix and fixed accepted tip must align before heartbeat")
var ErrState = errors.New("invalid durable heartbeat state")
var progressKey = []byte("health/v1/progress")

type Source interface {
	history.Source
	Status(context.Context) (p2psource.Status, error)
}
type Worker struct {
	DB             *store.Store
	History        *history.History
	Source         Source
	Chain, Account string
}
type Progress struct {
	Queued                bool
	MinimumReceivedHeight uint64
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

func (w *Worker) Step(ctx context.Context) (Progress, error) {
	var result Progress
	if w.DB == nil || !w.History.BoundTo(w.DB) || w.Source == nil || w.Chain == "" || w.Account == "" {
		return result, store.ErrConfig
	}
	if e := ctx.Err(); e != nil {
		return result, e
	}
	if e := w.DB.View(func(v store.View) error { return safety.Check(v) }); e != nil {
		return result, e
	}
	status, e := w.Source.Status(ctx)
	if e != nil {
		return result, e
	}
	g := chaincfg.RegressionNetParams.GenesisHash
	if !status.Ready || status.Genesis != *g || status.Headers != status.Filters {
		return result, ErrNotReady
	}
	var revision uint64
	var page registry.Page
	var previous *outbox.HealthWork
	var previousInvalid bool
	e = w.DB.View(func(v store.View) error {
		if e := safety.Check(v); e != nil {
			return e
		}
		revision = v.Revision
		saved, e := registry.SnapshotFrom(v, w.Chain)
		if e != nil {
			return e
		}
		page = saved.Page
		selected, e := history.Selected(v)
		if e != nil {
			return e
		}
		if page.Tip.Height != status.Headers || int(page.Tip.Height) >= len(selected) || !bytes.Equal(page.Tip.Hash, selected[page.Tip.Height][:]) {
			return ErrNotReady
		}
		raw, e := v.Get(progressKey)
		if e != nil {
			return e
		}
		if raw == nil {
			return nil
		}
		var p outbox.HealthWork
		if e = decode(raw, &p); e != nil {
			return e
		}
		if _, e = outbox.HealthItem(p); e != nil || p.Chain != w.Chain || p.Observer != w.Account || p.MinimumReceivedHeight > page.Snapshot.Height {
			return ErrState
		}
		item, e := outbox.HealthItem(p)
		if e != nil {
			return e
		}
		previousInvalid, e = outbox.CheckWorkFrom(v, w.Account, item)
		if e != nil {
			return e
		}
		previous = &p
		return nil
	})
	if e != nil {
		return result, e
	}
	desired := outbox.HealthWork{Chain: w.Chain, Observer: w.Account, Genesis: *g, Epoch: page.Snapshot.Height / 100, Height: page.Tip.Height, MinimumReceivedHeight: page.Snapshot.Height}
	copy(desired.Hash[:], page.Tip.Hash)
	if previous != nil && !previousInvalid && previous.Epoch == desired.Epoch && previous.Hash == desired.Hash && previous.Height == desired.Height && desired.MinimumReceivedHeight-previous.MinimumReceivedHeight < 20 {
		result.MinimumReceivedHeight = previous.MinimumReceivedHeight
		return result, nil
	}
	hash, e := w.Source.Hash(ctx, int64(page.Tip.Height))
	if e != nil {
		return result, e
	}
	if hash != desired.Hash {
		return result, ErrNotReady
	}
	// Refresh readiness and the selected position before committing. This is not
	// an execution-time guarantee; D13 must repeat currentness and receipt checks.
	status, e = w.Source.Status(ctx)
	if e != nil {
		return result, e
	}
	if !status.Ready || status.Genesis != *g || status.Headers != desired.Height || status.Filters != desired.Height {
		return result, ErrNotReady
	}
	hash, e = w.Source.Hash(ctx, int64(desired.Height))
	if e != nil {
		return result, e
	}
	if hash != desired.Hash {
		return result, ErrNotReady
	}
	if e = ctx.Err(); e != nil {
		return result, e
	}
	item, e := outbox.HealthItem(desired)
	if e != nil {
		return result, e
	}
	_, e = w.DB.Update(revision, func(tx *store.Tx) error {
		// Retire older local declarations including same-tip refreshes, retaining
		// immutable receipts. A queued health item is never a successful observation.
		if e := outbox.Invalidate(tx, w.Account, func(old outbox.Item) (bool, error) {
			if old.Kind != outbox.ReportHealth {
				return false, nil
			}
			var prior outbox.HealthWork
			if e := decode(old.Payload, &prior); e != nil {
				return false, e
			}
			if _, e := outbox.HealthItem(prior); e != nil {
				return false, e
			}
			if prior.Chain != w.Chain || prior.Observer != w.Account {
				return false, ErrState
			}
			return !bytes.Equal(old.Identity, item.Identity), nil
		}); e != nil {
			return e
		}
		if _, e := outbox.Stage(tx, w.Account, []outbox.Item{item}); e != nil {
			return e
		}
		return tx.Put(progressKey, item.Payload)
	})
	if e != nil {
		return result, e
	}
	return Progress{Queued: true, MinimumReceivedHeight: desired.MinimumReceivedHeight}, nil
}
