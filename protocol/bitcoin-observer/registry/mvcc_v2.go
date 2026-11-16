package registry

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
)

var activeV2Key = []byte("registry/v2/active")
var ErrPinLimit = errors.New("registry live pin limit exceeded")

// RegistryDB owns bounded readers over the observer's existing atomic store.
// There is no second database and no full-registry in-memory image. The owner
// must outlive every pin; deletion/GC of retained versions is intentionally absent.
type RegistryDB struct {
	db     *store.Store
	encode func([]byte) (string, error)
	mu     sync.Mutex
	pins   int
	limits RegistryLimits
}
type installationV2 struct {
	WorkStart                       *Point
	Ref                             rw.RegistrySnapshotRefV2
	Lineage                         string
	Current                         core.RegistryManifestV2
	Complete                        bool
	BaseEnd                         uint64
	BaseControls, BaseRegistrations uint64
}

func NewRegistryDB(db *store.Store, encode func([]byte) (string, error)) (*RegistryDB, error) {
	return NewRegistryDBWithLimits(db, encode, DefaultRegistryLimits())
}
func NewRegistryDBWithLimits(db *store.Store, encode func([]byte) (string, error), limits RegistryLimits) (*RegistryDB, error) {
	if db == nil || encode == nil {
		return nil, ErrSnapshot
	}
	if err := limits.Validate(); err != nil {
		return nil, err
	}
	return &RegistryDB{db: db, encode: encode, limits: limits}, nil
}
func localRef(ref rw.RegistrySnapshotRefV2) SnapshotRefV2 {
	return SnapshotRefV2{Manifest: ref.State.Core(), Height: ref.NaxaHeight, BlockID: ref.NaxaBlockId, Anchor: Point{Height: ref.ScanAnchor.Height, Hash: ref.ScanAnchor.Hash}, Tip: Point{Height: ref.AcceptedTip.Height, Hash: ref.AcceptedTip.Hash}}
}
func installKey(id string) []byte { return []byte("registry/v2/view/" + id) }
func versionKey(lineage, kind string, item []byte, revision uint64) []byte {
	p := versionPrefix(lineage, kind, item)
	return binary.BigEndian.AppendUint64(p, revision)
}
func versionPrefix(lineage, kind string, item []byte) []byte {
	return []byte("registry/v2/lineage/" + lineage + "/" + kind + "/" + hex.EncodeToString(item) + "/")
}
func decodeV2(b []byte, v any) error {
	if len(b) == 0 {
		return ErrSnapshot
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return ErrSnapshot
	}
	var trailing any
	if !errors.Is(d.Decode(&trailing), io.EOF) {
		return ErrSnapshot
	}
	return nil
}
func putV2(tx *registryTx, k []byte, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return tx.Put(k, b)
}
func (d *RegistryDB) update(ctx context.Context, fn func(*registryTx) error) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	var rev uint64
	if e := d.db.View(func(v store.View) error { rev = v.Revision; return nil }); e != nil {
		return e
	}
	_, e := d.db.Update(rev, func(tx *store.Tx) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		usage, e := readUsage(tx)
		if e != nil {
			return e
		}
		bounded := &registryTx{tx: tx, usage: usage, limits: d.limits}
		if e = fn(bounded); e != nil {
			return e
		}
		body, e := json.Marshal(bounded.usage)
		if e != nil {
			return e
		}
		if len(registryUsageKey)+len(body) > registryCounterReserve {
			return store.ErrBudget
		}
		return tx.Put(registryUsageKey, body)
	})
	if errors.Is(e, store.ErrBudget) && !errors.Is(e, ErrLocalBudget) {
		return fmt.Errorf("%w: limits=%+v: %w", ErrLocalBudget, d.limits, e)
	}
	return e
}
func readInstall(get interface{ Get([]byte) ([]byte, error) }, id string) (installationV2, error) {
	var v installationV2
	if len(id) != 64 {
		return v, ErrSnapshot
	}
	if _, e := hex.DecodeString(id); e != nil {
		return v, ErrSnapshot
	}
	b, e := get.Get(installKey(id))
	if e != nil {
		return v, e
	}
	e = decodeV2(b, &v)
	if e != nil {
		return v, e
	}
	if e = rw.ValidateSnapshot(v.Ref); e != nil {
		return v, ErrSnapshot
	}
	hash, e := localRef(v.Ref).ContentViewID()
	if e != nil || hex.EncodeToString(hash[:]) != id || len(v.Lineage) != 64 || v.Current.Revision > v.Ref.State.Revision || v.BaseEnd > v.Current.Revision {
		return v, ErrSnapshot
	}
	if _, e = hex.DecodeString(v.Lineage); e != nil {
		return v, ErrSnapshot
	}
	return v, nil
}

// BeginInstall starts/restarts a bounded installation. Passing a pin permits
// append-only prefix reuse. A rejected prefix must be rebuilt with a nil base;
// it must never overwrite another lineage's events or reinterpret old pins.
func (d *RegistryDB) BeginInstall(ctx context.Context, ref rw.RegistrySnapshotRefV2, base *PinnedReader) (string, error) {
	if e := rw.ValidateSnapshot(ref); e != nil {
		return "", e
	}
	if ref.State.Paused {
		return "", ErrSnapshot
	}
	lr := localRef(ref)
	hash, e := lr.ContentViewID()
	if e != nil {
		return "", e
	}
	id := hex.EncodeToString(hash[:])
	current, e := rw.InitialState(ref)
	if e != nil {
		return "", e
	}
	var start *Point
	if base != nil {
		start = base.ref.WorkStart
	}
	lineage := id
	end := uint64(0)
	if base != nil {
		if base.owner != d || base.isClosed() {
			return "", ErrSnapshot
		}
		b := base.ref.Manifest
		m := ref.State.Core()
		if ref.NaxaHeight < base.ref.Height || b.Revision > m.Revision || b.ChainID != m.ChainID || !bytes.Equal(b.Genesis, m.Genesis) || !bytes.Equal(b.RootBindingDigest, m.RootBindingDigest) || b.LegacyIDReserve != m.LegacyIDReserve || !bytes.Equal(b.LegacyDigest, m.LegacyDigest) {
			return "", ErrSnapshot
		}
		current = b
		current.PolicyVersion = m.PolicyVersion
		current.SafetyStateVersion = m.SafetyStateVersion
		current.Paused = m.Paused
		lineage = base.lineage
		end = b.Revision
	}
	err := d.update(ctx, func(tx *registryTx) error {
		raw, e := tx.Get(installKey(id))
		if e != nil {
			return e
		}
		if raw != nil {
			var old installationV2
			if e = decodeV2(raw, &old); e != nil {
				return e
			}
			oh, _ := localRef(old.Ref).ContentViewID()
			if oh != hash || ref.NaxaHeight < old.Ref.NaxaHeight {
				return ErrSnapshot
			}
			old.Ref = ref
			return putV2(tx, installKey(id), old)
		}
		leaseKey := versionKey(lineage, "installer", nil, 0)
		holder, e := tx.Get(leaseKey)
		if e != nil {
			return e
		}
		if holder != nil && !bytes.Equal(holder, []byte(id)) {
			return store.ErrConflict
		}
		if base != nil {
			raw, e := tx.Get(versionKey(lineage, "head", nil, 0))
			if e != nil {
				return e
			}
			var head core.RegistryManifestV2
			if e = decodeV2(raw, &head); e != nil {
				return e
			}
			if head.Revision != base.ref.Manifest.Revision || !bytes.Equal(head.EventDigest, base.ref.Manifest.EventDigest) || !bytes.Equal(head.ControlDigest, base.ref.Manifest.ControlDigest) {
				return store.ErrConflict
			}
		}
		if e = tx.Put(leaseKey, []byte(id)); e != nil {
			return e
		}
		queue, e := readWorkQueue(tx)
		if e != nil {
			return e
		}
		if tx.usage.Pending+uint64(len(queue)) >= uint64(tx.effectiveLimits().MaxPending) {
			return ErrWorkLimit
		}
		pending, e := readPendingInstalls(tx)
		if e != nil {
			return e
		}
		if uint64(len(pending)) != tx.usage.Pending {
			return store.ErrCorrupt
		}
		pending = append(pending, id)
		if e = putV2(tx, pendingInstallsKey, pending); e != nil {
			return e
		}
		tx.usage.Pending++
		return putV2(tx, installKey(id), installationV2{WorkStart: start, Ref: ref, Lineage: lineage, Current: current, BaseEnd: end, BaseControls: current.ControlCount, BaseRegistrations: current.RegistrationCount})
	})
	return id, err
}
func sameManifest(a, b core.RegistryManifestV2) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return bytes.Equal(x, y)
}

// ApplyPage verifies canonical hashes/counters before staging bounded rows. One
// transaction includes every event in the page and its durable resume cursor.
func (d *RegistryDB) ApplyPage(ctx context.Context, id string, events []rw.PublicRegistryRevisionV2) error {
	if len(events) == 0 || len(events) > 128 {
		return ErrSnapshot
	}
	size := 0
	for _, v := range events {
		size += v.Size()
		if v.Size() > 2048 || size > 256<<10 {
			return ErrSnapshot
		}
	}
	return d.update(ctx, func(tx *registryTx) error {
		stage, e := readInstall(tx, id)
		if e != nil {
			return e
		}
		if stage.Complete {
			return ErrSnapshot
		}
		holder, e := tx.Get(versionKey(stage.Lineage, "installer", nil, 0))
		if e != nil {
			return e
		}
		if !bytes.Equal(holder, []byte(id)) {
			return store.ErrConflict
		}
		for _, wire := range events {
			if e = ctx.Err(); e != nil {
				return e
			}
			v, err := wire.Core()
			if err != nil {
				return err
			}
			if v.Revision > stage.Ref.State.Revision {
				return ErrSnapshot
			}
			next, err := core.VerifyPublicRevision(stage.Current, v)
			if err != nil {
				return err
			}
			eventKey := versionKey(stage.Lineage, "revision", nil, v.Revision)
			old, err := tx.Get(eventKey)
			if err != nil {
				return err
			}
			raw, err := json.Marshal(v)
			if err != nil {
				return err
			}
			if old != nil && !bytes.Equal(old, raw) {
				return ErrSnapshot
			}
			if err = tx.Put(eventKey, raw); err != nil {
				return err
			}
			if err = d.stageEvent(tx, &stage, v); err != nil {
				return err
			}
			stage.Current = next
		}
		return putV2(tx, installKey(id), stage)
	})
}
func (d *RegistryDB) stageEvent(tx *registryTx, s *installationV2, v core.PublicRevision) error {
	switch v.Kind {
	case core.ControlAdded:
		k := versionKey(s.Lineage, "control", v.Script, 0)
		old, e := tx.Get(k)
		if e != nil {
			return e
		}
		if old != nil {
			return ErrSnapshot
		}
		return tx.Put(k, binary.BigEndian.AppendUint64(nil, v.Revision))
	case core.AddressRegistered, core.LegacyImported:
		var a Address
		var recipient []byte
		if v.Binding != nil {
			b := v.Binding
			r := b.Registration
			recipient = b.Recipient
			a = Address{ID: r.ID, Script: v.Script, ScanStartBlock: Point{Height: r.ScanStartBlock.Height, Hash: r.ScanStartBlock.Hash}, Status: "Registered"}
		} else if v.Legacy != nil {
			b := v.Legacy
			r := b.Record.Registration
			recipient = b.Owner
			a = Address{LegacyRecipient: b.Record.Entry.Recipient, ID: r.ID, Script: b.Record.Entry.Script, ScanStartBlock: Point{Height: r.ScanStartBlock.Height, Hash: r.ScanStartBlock.Hash}, Status: "Registered"}
		} else {
			return ErrSnapshot
		}
		if s.WorkStart == nil || a.ScanStartBlock.Height < s.WorkStart.Height {
			p := a.ScanStartBlock
			p.Hash = bytes.Clone(p.Hash)
			s.WorkStart = &p
		}
		existing, e := tx.Get(versionKey(s.Lineage, "latest", a.Script, 0))
		if e != nil {
			return e
		}
		if existing != nil {
			return ErrSnapshot
		}
		a.Recipient, e = d.encode(recipient)
		if e != nil || a.Recipient == "" {
			return ErrSnapshot
		}
		control, e := tx.Get(versionKey(s.Lineage, "control", a.Script, 0))
		if e != nil {
			return e
		}
		if len(control) != 8 || binary.BigEndian.Uint64(control) > v.Revision {
			return ErrSnapshot
		}
		for _, k := range [][]byte{versionKey(s.Lineage, "registration", binary.BigEndian.AppendUint64(nil, a.ID), 0), versionKey(s.Lineage, "account", recipient, 0)} {
			old, e := tx.Get(k)
			if e != nil {
				return e
			}
			if old != nil {
				return ErrSnapshot
			}
			if e = tx.Put(k, a.Script); e != nil {
				return e
			}
		}
		if e = putV2(tx, versionKey(s.Lineage, "address", a.Script, v.Revision), a); e != nil {
			return e
		}
		if e = tx.Put(versionKey(s.Lineage, "latest", a.Script, 0), binary.BigEndian.AppendUint64(nil, v.Revision)); e != nil {
			return e
		}
		job := BackfillJob{RegistrationID: a.ID, RegistryVersion: s.Ref.State.Revision, Script: a.Script, Anchor: a.ScanStartBlock, Target: installedRef(*s).Tip, NextHeight: a.ScanStartBlock.Height, Status: "Pending"}
		return putV2(tx, versionKey(s.Lineage, "job", nil, v.Revision), job)
	case core.AddressStatusChanged:
		return ErrSnapshot

	default:
		return ErrSnapshot
	}
}

// Activate is the sole publication point. Staged jobs become visible with the
// same active pointer; no scanner may enumerate unactivated lineage rows.
func (d *RegistryDB) Activate(ctx context.Context, id string) error {
	return d.update(ctx, func(tx *registryTx) error {
		s, e := readInstall(tx, id)
		if e != nil {
			return e
		}
		if !sameManifest(s.Current, s.Ref.State.Core()) {
			return ErrSnapshot
		}
		active, e := tx.Get(activeV2Key)
		if e != nil {
			return e
		}
		if active != nil && string(active) != id {
			old, e := readInstall(tx, string(active))
			if e != nil {
				return e
			}
			if old.Ref.NaxaHeight >= s.Ref.NaxaHeight {
				return store.ErrConflict
			}
		}
		if !s.Complete && (s.Current.ControlCount > s.BaseControls || s.Current.RegistrationCount > s.BaseRegistrations) {
			queue, e := readWorkQueue(tx)
			if e != nil {
				return e
			}
			if len(queue) >= 16 {
				return ErrWorkLimit
			}
			queue = append(queue, id)
			if e = putV2(tx, workQueueKey, queue); e != nil {
				return e
			}
		}
		if !s.Complete {
			if tx.usage.Pending == 0 {
				return store.ErrCorrupt
			}
			pending, e := readPendingInstalls(tx)
			if e != nil {
				return e
			}
			found := -1
			for i, v := range pending {
				if v == id {
					found = i
				}
			}
			if found < 0 {
				return store.ErrCorrupt
			}
			pending = append(pending[:found], pending[found+1:]...)
			if e = putV2(tx, pendingInstallsKey, pending); e != nil {
				return e
			}
			tx.usage.Pending--
		}
		if e = verifyLegacyBase(tx, s); e != nil {
			return e
		}
		s.Complete = true
		if e = putV2(tx, installKey(id), s); e != nil {
			return e
		}
		if e = putV2(tx, versionKey(s.Lineage, "head", nil, 0), s.Current); e != nil {
			return e
		}
		if e = tx.Delete(versionKey(s.Lineage, "installer", nil, 0)); e != nil {
			return e
		}
		return tx.Put(activeV2Key, []byte(id))
	})
}

// PinnedReader fixes a lineage and maximum event revision. New staged rows and
// later activations cannot alter its view. Close releases only its live slot;
// durable referenced rows are retained for outbox/reorg recovery.
type PinnedReader struct {
	owner       *RegistryDB
	id, lineage string
	ref         SnapshotRefV2
	mu          sync.Mutex
	closed      bool
}

func (p *PinnedReader) isClosed() bool     { p.mu.Lock(); defer p.mu.Unlock(); return p.closed }
func (p *PinnedReader) Ref() SnapshotRefV2 { return cloneRefV2(p.ref) }
func (p *PinnedReader) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.closed {
		p.closed = true
		p.owner.mu.Lock()
		p.owner.pins--
		p.owner.mu.Unlock()
	}
	return nil
}
func (d *RegistryDB) OpenActive(ctx context.Context) (*PinnedReader, error) {
	var id []byte
	e := d.db.View(func(v store.View) error { var e error; id, e = v.Get(activeV2Key); return e })
	if e != nil {
		return nil, e
	}
	return d.Open(ctx, string(id))
}
func (d *RegistryDB) Open(ctx context.Context, id string) (*PinnedReader, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	var s installationV2
	e := d.db.View(func(v store.View) error { var e error; s, e = readInstall(v, id); return e })
	if e != nil {
		return nil, e
	}
	if !s.Complete || !sameManifest(s.Current, s.Ref.State.Core()) {
		return nil, ErrSnapshot
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.pins >= 16 {
		return nil, ErrPinLimit
	}
	d.pins++
	return &PinnedReader{owner: d, id: id, lineage: s.Lineage, ref: cloneRefV2(installedRef(s))}, nil
}
func (p *PinnedReader) Lookup(ctx context.Context, script []byte) (Address, bool, error) {
	if e := ctx.Err(); e != nil {
		return Address{}, false, e
	}
	if p.isClosed() {
		return Address{}, false, store.ErrClosed
	}
	if !supportedV2Script(script) {
		return Address{}, false, nil
	}
	var a Address
	found := false
	e := p.owner.db.View(func(v store.View) error {
		prefix := versionPrefix(p.lineage, "address", script)
		k, b, e := v.SeekLE(prefix, versionKey(p.lineage, "address", script, p.ref.Manifest.Revision))
		if e != nil || k == nil {
			return e
		}
		if len(k) != len(prefix)+8 {
			return ErrSnapshot
		}
		if e = decodeV2(b, &a); e != nil {
			return e
		}
		if !bytes.Equal(a.Script, script) || a.ID == 0 {
			return ErrSnapshot
		}
		found = true
		return nil
	})
	return a, found, e
}
func supportedV2Script(s []byte) bool {
	return len(s) == 34 && s[0] == 0x51 && s[1] == 32 || len(s) == 22 && s[0] == 0 && s[1] == 20
}
func (p *PinnedReader) Controlled(ctx context.Context, script []byte) (bool, error) {
	if e := ctx.Err(); e != nil {
		return false, e
	}
	if p.isClosed() {
		return false, store.ErrClosed
	}
	if !supportedV2Script(script) {
		return false, nil
	}
	found := false
	e := p.owner.db.View(func(v store.View) error {
		b, e := v.Get(versionKey(p.lineage, "control", script, 0))
		if e != nil || b == nil {
			return e
		}
		if len(b) != 8 {
			return ErrSnapshot
		}
		found = binary.BigEndian.Uint64(b) <= p.ref.Manifest.Revision
		return nil
	})
	return found, e
}
func (p *PinnedReader) String() string {
	return fmt.Sprintf("%s@%d", p.lineage, p.ref.Manifest.Revision)
}

// Progress is the durable next-page watermark; callers resume rather than retry
// an already committed page after cancellation or an uncertain transport result.
func (d *RegistryDB) Progress(ctx context.Context, id string) (uint64, bool, error) {
	if e := ctx.Err(); e != nil {
		return 0, false, e
	}
	var s installationV2
	e := d.db.View(func(v store.View) error { var e error; s, e = readInstall(v, id); return e })
	return s.Current.Revision, s.Complete, e
}

// BackfillPage examines at most limit event slots. Only registrations added by
// this installation are returned, never every address on a height-only refresh.
// A caller persists next atomically with its own work in this same Store.
func (p *PinnedReader) BackfillPage(ctx context.Context, after uint64, limit uint32) (jobs []BackfillJob, next uint64, complete bool, err error) {
	if e := ctx.Err(); e != nil {
		return nil, 0, false, e
	}
	if p.isClosed() {
		return nil, 0, false, store.ErrClosed
	}
	if limit == 0 || limit > 128 {
		return nil, 0, false, ErrSnapshot
	}
	err = p.owner.db.View(func(v store.View) error {
		s, e := readInstall(v, p.id)
		if e != nil {
			return e
		}
		if after < s.BaseEnd {
			after = s.BaseEnd
		}
		if after > p.ref.Manifest.Revision {
			return ErrSnapshot
		}
		next = after
		for i := uint32(0); i < limit && next < p.ref.Manifest.Revision; i++ {
			if e = ctx.Err(); e != nil {
				return e
			}
			next++
			b, e := v.Get(versionKey(p.lineage, "job", nil, next))
			if e != nil {
				return e
			}
			if b == nil {
				continue
			}
			var job BackfillJob
			if e = decodeV2(b, &job); e != nil {
				return e
			}
			jobs = append(jobs, job)
		}
		complete = next == p.ref.Manifest.Revision
		return nil
	})
	if err != nil {
		return nil, 0, false, err
	}
	return
}

func installedRef(s installationV2) SnapshotRefV2 {
	r := localRef(s.Ref)
	r.WorkStart = s.WorkStart
	return cloneRefV2(r)
}
