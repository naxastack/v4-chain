package registry

import (
	"context"
	"errors"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
)

var workQueueKey = []byte("registry/v2/work-queue")

type PendingView struct {
	ID  string
	Ref SnapshotRefV2
}

func readWorkQueue(r interface{ Get([]byte) ([]byte, error) }) ([]string, error) {
	b, e := r.Get(workQueueKey)
	if e != nil || b == nil {
		return nil, e
	}
	var ids []string
	if e = decodeV2(b, &ids); e != nil {
		return nil, e
	}
	if len(ids) > 16 {
		return nil, store.ErrCorrupt
	}
	for i, id := range ids {
		if len(id) != 64 {
			return nil, store.ErrCorrupt
		}
		for j := 0; j < i; j++ {
			if ids[j] == id {
				return nil, store.ErrCorrupt
			}
		}
	}
	return ids, nil
}

// PendingViews is a bounded durable FIFO, never a registry-address image. New
// registrations cannot supersede unfinished scans/assembly from an older view.
func (d *RegistryDB) PendingViews(ctx context.Context) (views []PendingView, err error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	err = d.db.View(func(v store.View) error {
		ids, e := readWorkQueue(v)
		if e != nil {
			return e
		}
		for _, id := range ids {
			if e = ctx.Err(); e != nil {
				return e
			}
			s, e := readInstall(v, id)
			if e != nil {
				return e
			}
			if !s.Complete {
				return ErrSnapshot
			}
			views = append(views, PendingView{ID: id, Ref: cloneRefV2(installedRef(s))})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}

// CompleteWork is called only after both scan and evidence watermarks reach the
// captured target. It removes the FIFO head, never facts, jobs or outbox IDs.
func (d *RegistryDB) CompleteWork(ctx context.Context, id string) error {
	return d.update(ctx, func(tx *registryTx) error {
		ids, e := readWorkQueue(tx)
		if e != nil {
			return e
		}
		if len(ids) == 0 || ids[0] != id {
			return store.ErrConflict
		}
		return putV2(tx, workQueueKey, ids[1:])
	})
}

// PageFromV2 is internal scan metadata only. It does not fabricate a v1 Ref or
// materialize Controls/Addresses, and must never be passed to NewIndex.
func PageFromV2(ref SnapshotRefV2) Page {
	copy := cloneRefV2(ref)
	p := Page{V2: &copy, Anchor: copy.Anchor, Tip: copy.Tip, Total: copy.Manifest.RegistrationCount}
	if copy.WorkStart != nil {
		p.Anchor = *copy.WorkStart
	}
	return p
}

// RecoveryPagesFrom includes the active view plus at most sixteen queued views.
// It is callback-scoped so coordinated recovery sees the same installation set.
func RecoveryPagesFrom(r interface{ Get([]byte) ([]byte, error) }, chain string) ([]Page, error) {
	ids, e := readWorkQueue(r)
	if e != nil {
		return nil, e
	}
	active, e := r.Get(activeV2Key)
	if e != nil {
		return nil, e
	}
	if active == nil {
		return nil, ErrSnapshot
	}
	seen := false
	for _, id := range ids {
		if id == string(active) {
			seen = true
		}
	}
	if !seen {
		ids = append(ids, string(active))
	}
	pages := make([]Page, 0, len(ids))
	for _, id := range ids {
		s, e := readInstall(r, id)
		if e != nil {
			return nil, e
		}
		if !s.Complete || s.Ref.State.NaxaChainId != chain {
			return nil, ErrSnapshot
		}
		pages = append(pages, PageFromV2(installedRef(s)))
	}
	return pages, nil
}

// ErrWorkLimit is backpressure: finish queued work before admitting a new view.
// It is distinct from exhausted byte/record budgets, which remain terminal.
var ErrWorkLimit = errors.New("registry installation/work slots full; drain existing work")
var pendingInstallsKey = []byte("registry/v2/pending-installs")

type PendingInstallation struct {
	ID       string
	Snapshot rw.RegistrySnapshotRefV2
}

func readPendingInstalls(r interface{ Get([]byte) ([]byte, error) }) ([]string, error) {
	b, e := r.Get(pendingInstallsKey)
	if e != nil || b == nil {
		return nil, e
	}
	var ids []string
	if e = decodeV2(b, &ids); e != nil {
		return nil, e
	}
	if len(ids) > 16 {
		return nil, store.ErrCorrupt
	}
	for i, id := range ids {
		if len(id) != 64 {
			return nil, store.ErrCorrupt
		}
		for j := 0; j < i; j++ {
			if ids[j] == id {
				return nil, store.ErrCorrupt
			}
		}
	}
	return ids, nil
}

// PendingInstallations recovers the original fixed query reference after a
// restart, including a first installation which has not published active yet.
func (d *RegistryDB) PendingInstallations(ctx context.Context) (out []PendingInstallation, err error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	err = d.db.View(func(v store.View) error {
		ids, e := readPendingInstalls(v)
		if e != nil {
			return e
		}
		for _, id := range ids {
			s, e := readInstall(v, id)
			if e != nil {
				return e
			}
			if s.Complete {
				return ErrSnapshot
			}
			out = append(out, PendingInstallation{ID: id, Snapshot: s.Ref})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}

func (d *RegistryDB) ActiveID(ctx context.Context) (id string, present bool, err error) {
	if e := ctx.Err(); e != nil {
		return "", false, e
	}
	err = d.db.View(func(v store.View) error {
		b, e := v.Get(activeV2Key)
		if e != nil {
			return e
		}
		if b != nil {
			if len(b) != 64 {
				return ErrSnapshot
			}
			id = string(b)
			present = true
		}
		return nil
	})
	return
}

// ViewRef reads completed installation metadata without acquiring another live
// reader slot. It cannot expose scripts from an unfinished installation.
func (d *RegistryDB) ViewRef(ctx context.Context, id string) (SnapshotRefV2, error) {
	if e := ctx.Err(); e != nil {
		return SnapshotRefV2{}, e
	}
	var s installationV2
	e := d.db.View(func(v store.View) error { var e error; s, e = readInstall(v, id); return e })
	if e != nil {
		return SnapshotRefV2{}, e
	}
	if !s.Complete || !sameManifest(s.Current, s.Ref.State.Core()) {
		return SnapshotRefV2{}, ErrSnapshot
	}
	return cloneRefV2(installedRef(s)), nil
}
