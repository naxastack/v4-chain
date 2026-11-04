// Package outbox persists a single observer account's ordered submission queue.
// Transport is a D13 port; this package neither signs nor assumes chain success.
package outbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/dydxprotocol/v4-chain/bitcoin-observer/safety"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

type Kind string

const (
	Header         Kind = "Header"
	TxEvidence     Kind = "TxEvidence"
	CoverageBatch  Kind = "CoverageBatch"
	ReportCoverage Kind = "ReportCoverage"
	ReportHealth   Kind = "ReportHealth"
)
const MaxEntries = 4096

var (
	ErrState    = errors.New("invalid durable outbox state")
	ErrEmpty    = errors.New("outbox empty")
	ErrDeferred = errors.New("outbox retry deferred")
	ErrBusy     = errors.New("observer account submission already in flight")
	ErrObsolete = errors.New("work is no longer current; retained without submission")
)

type Item struct {
	Kind                      Kind
	Identity, Payload, Domain []byte
}

func copyItem(v Item) Item {
	return Item{Kind: v.Kind, Identity: bytes.Clone(v.Identity), Payload: bytes.Clone(v.Payload), Domain: bytes.Clone(v.Domain)}
}

// Identity is the kind-specific receipt key (header hash, evidence position,
// scope+digest, scope+observer or health epoch+observer+tip), NOT an outpoint for
// every message. Domain is an opaque local stream selector, not new V encoding.
type entry struct {
	Item        Item
	Status      string
	Receipt     []byte
	Attempts    uint32
	NextAttempt int64
	Invalidated bool
}
type metadata struct {
	Format     uint32
	Account    string
	Head, Tail uint64
}
type getter interface{ Get([]byte) ([]byte, error) }

var metaKey = []byte("outbox/v1/meta")
var accountKey = []byte("outbox/v1/account")

func entryKey(n uint64) []byte { return []byte(fmt.Sprintf("outbox/v1/entry/%010d", n)) }
func receiptLogKey(n uint64, receipt []byte) []byte {
	h := sha256.Sum256(receipt)
	return []byte(fmt.Sprintf("outbox/v1/receipt/%010d/%x", n, h))
}
func archiveReceipt(tx *store.Tx, n uint64, receipt []byte) error {
	if len(receipt) == 0 {
		return nil
	}
	key := receiptLogKey(n, receipt)
	prior, e := tx.Get(key)
	if e != nil {
		return e
	}
	if prior != nil {
		if !bytes.Equal(prior, receipt) {
			return ErrState
		}
		return nil
	}
	return tx.Put(key, receipt)
}
func identityKey(v Item) []byte {
	h := sha256.Sum256(append(append([]byte(v.Kind), 0), v.Identity...))
	return []byte("outbox/v1/identity/" + hex.EncodeToString(h[:]))
}
func valid(v Item) bool {
	return (v.Kind == Header || v.Kind == TxEvidence || v.Kind == CoverageBatch || v.Kind == ReportCoverage || v.Kind == ReportHealth) && len(v.Identity) > 0 && len(v.Identity) <= 512 && len(v.Payload) > 0 && len(v.Payload) <= 2<<20 && len(v.Domain) <= 512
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
func loadMeta(r getter, account string) (metadata, error) {
	b, e := r.Get(metaKey)
	if e != nil {
		return metadata{}, e
	}
	bound, e := r.Get(accountKey)
	if e != nil {
		return metadata{}, e
	}
	m := metadata{Format: 1, Account: account}
	if b == nil {
		if bound != nil {
			return m, ErrState
		}
		return m, nil
	}
	if !bytes.Equal(bound, []byte(account)) {
		return m, ErrState
	}
	if e = decode(b, &m); e != nil {
		return m, e
	}
	if m.Format != 1 || m.Account != account || m.Head > m.Tail || m.Tail > MaxEntries {
		return m, ErrState
	}
	return m, nil
}
func loadEntry(r getter, n uint64) (entry, error) {
	b, e := r.Get(entryKey(n))
	if e != nil {
		return entry{}, e
	}
	var v entry
	if e = decode(b, &v); e != nil {
		return v, e
	}
	if !valid(v.Item) || (v.Status != "Pending" && v.Status != "Done" && v.Status != "Superseded" && v.Status != "LegacyObsolete") || len(v.Receipt) > 65536 || (v.Status == "Done" && len(v.Receipt) == 0) || (v.Status != "Done" && len(v.Receipt) != 0) {
		return v, ErrState
	}
	if v.Invalidated && v.Status == "Pending" {
		return v, ErrState
	}
	marker, err := r.Get(legacyDisabledKey)
	if err != nil {
		return v, err
	}
	if marker != nil {
		if !bytes.Equal(marker, []byte{1}) {
			return v, ErrState
		}
		if IsLegacy(v.Item.Kind) {
			v.Invalidated = true
			if v.Status == "Pending" {
				v.Status = "LegacyObsolete"
			}
		}
	}
	return v, nil
}
func put(tx *store.Tx, k []byte, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return tx.Put(k, b)
}

// Stage runs inside the same store transaction as facts and the assembly cursor.
// All retained entries count toward a bounded audit archive; it never deletes
// evidence to make space. Exhaustion pauses the producer instead of dropping.
func Stage(tx *store.Tx, account string, items []Item) ([]uint64, error) {
	if tx == nil || account == "" || len(account) > 128 || len(items) > MaxEntries {
		return nil, store.ErrConfig
	}
	m, e := loadMeta(tx, account)
	if e != nil {
		return nil, e
	}
	ids := make([]uint64, 0, len(items))
	for _, v := range items {
		if !valid(v) {
			return nil, store.ErrConfig
		}
		k := identityKey(v)
		b, e := tx.Get(k)
		if e != nil {
			return nil, e
		}
		if b != nil {
			var n uint64
			if e = decode(b, &n); e != nil {
				return nil, e
			}
			if n >= m.Tail {
				return nil, ErrState
			}
			prior, e := loadEntry(tx, n)
			if e != nil {
				return nil, e
			}
			a, _ := json.Marshal(prior.Item)
			body, _ := json.Marshal(v)
			if !bytes.Equal(a, body) {
				return nil, ErrState
			}
			if prior.Invalidated {
				if e = archiveReceipt(tx, n, prior.Receipt); e != nil {
					return nil, e
				}
				prior.Invalidated = false
				prior.Status = "Pending"
				prior.Receipt = nil
				prior.Attempts = 0
				prior.NextAttempt = 0
				if e = put(tx, entryKey(n), prior); e != nil {
					return nil, e
				}
				if n < m.Head {
					m.Head = n
				}
			}
			ids = append(ids, n)
			continue
		}
		if m.Tail >= MaxEntries {
			return nil, store.ErrBudget
		}
		n := m.Tail
		m.Tail++
		if e = put(tx, entryKey(n), entry{Item: v, Status: "Pending"}); e != nil {
			return nil, e
		}
		if e = put(tx, k, n); e != nil {
			return nil, e
		}
		ids = append(ids, n)
	}
	if e = tx.Put(accountKey, []byte(account)); e != nil {
		return nil, e
	}
	if e = put(tx, metaKey, m); e != nil {
		return nil, e
	}
	return ids, nil
}
func advance(tx *store.Tx, m *metadata) error {
	for m.Head < m.Tail {
		v, e := loadEntry(tx, m.Head)
		if e != nil {
			return e
		}
		if v.Status == "Pending" {
			break
		}
		m.Head++
	}
	if e := tx.Put(accountKey, []byte(m.Account)); e != nil {
		return e
	}
	return put(tx, metaKey, m)
}

// Invalidate severs current usability of matching positions/streams, including
// old acknowledged work. All payloads and receipt history survive. It is staged
// atomically with the history and business reference rewind by the coordinator.
func Invalidate(tx *store.Tx, account string, match func(Item) (bool, error)) error {
	if tx == nil || match == nil {
		return store.ErrConfig
	}
	m, e := loadMeta(tx, account)
	if e != nil {
		return e
	}
	for n := uint64(0); n < m.Tail; n++ {
		v, e := loadEntry(tx, n)
		if e != nil {
			return e
		}
		yes, e := match(copyItem(v.Item))
		if e != nil {
			return e
		}
		if !yes || v.Invalidated {
			continue
		}
		if e = archiveReceipt(tx, n, v.Receipt); e != nil {
			return e
		}
		v.Invalidated = true
		if v.Status == "Pending" {
			v.Status = "Superseded"
		}
		if e = put(tx, entryKey(n), v); e != nil {
			return e
		}
	}
	return advance(tx, &m)
}

// Supersede stops work for an obsolete V, without erasing any receipt or fact.
// Shared Header/TxEvidence use no domain and remain independently reusable.
func Supersede(tx *store.Tx, account string, domain []byte) error {
	if len(domain) == 0 {
		return store.ErrConfig
	}
	return Invalidate(tx, account, func(v Item) (bool, error) { return bytes.Equal(v.Domain, domain), nil })
}

// Transport.Check must enforce current domain, canonical block and prerequisite
// receipts/parent qualification. Missing D13 transport never defaults to success.
type Transport interface {
	Check(context.Context, Item) error
	Receipt(context.Context, Item) ([]byte, bool, error)
	Submit(context.Context, Item) ([]byte, error)
}

// One Queue instance is owned by the node's single account submit coordinator.
// ProcessOne serializes it across goroutines; producers may Stage concurrently.
type Queue struct {
	db      *store.Store
	account string
	mu      sync.Mutex
	now     func() time.Time
}

func New(db *store.Store, account string) (*Queue, error) {
	if db == nil || account == "" || len(account) > 128 {
		return nil, store.ErrConfig
	}
	e := db.View(func(v store.View) error {
		m, e := loadMeta(v, account)
		if e != nil {
			return e
		}
		for n := uint64(0); n < m.Tail; n++ {
			r, e := loadEntry(v, n)
			if e != nil {
				return e
			}
			if n < m.Head && r.Status == "Pending" {
				return ErrState
			}
			if len(r.Receipt) > 0 {
				archived, e := v.Get(receiptLogKey(n, r.Receipt))
				if e != nil {
					return e
				}
				if !bytes.Equal(archived, r.Receipt) {
					return ErrState
				}
			}
			b, e := v.Get(identityKey(r.Item))
			if e != nil {
				return e
			}
			var position uint64
			if e = decode(b, &position); e != nil || position != n {
				return ErrState
			}
		}
		return nil
	})
	if e != nil {
		return nil, e
	}
	return &Queue{db: db, account: account, now: time.Now}, nil
}
func (q *Queue) persist(n uint64, receipt []byte, cause error) error {
	var revision uint64
	if e := q.db.View(func(v store.View) error { revision = v.Revision; return nil }); e != nil {
		return e
	}
	_, e := q.db.Update(revision, func(tx *store.Tx) error {
		m, e := loadMeta(tx, q.account)
		if e != nil {
			return e
		}
		if m.Head != n {
			return store.ErrConflict
		}
		v, e := loadEntry(tx, n)
		if e != nil {
			return e
		}
		if v.Status != "Pending" {
			return store.ErrConflict
		}
		if errors.Is(cause, ErrObsolete) {
			v.Status = "Superseded"
			if IsLegacy(v.Item.Kind) {
				v.Status = "LegacyObsolete"
			}
			v.Invalidated = true
		} else if cause == nil {
			if len(receipt) == 0 || len(receipt) > 65536 {
				return ErrState
			}
			v.Status = "Done"
			v.Receipt = bytes.Clone(receipt)
			if e = archiveReceipt(tx, n, receipt); e != nil {
				return e
			}
		} else {
			if v.Attempts >= 1000000 {
				return store.ErrBudget
			}
			v.Attempts++
			shift := v.Attempts
			if shift > 6 {
				shift = 6
			}
			var jitter [1]byte
			if _, e = rand.Read(jitter[:]); e != nil {
				return e
			}
			delay := time.Duration(1<<shift)*500*time.Millisecond + time.Duration(jitter[0])*time.Millisecond
			v.NextAttempt = q.now().Add(delay).UnixNano()
		}
		if e = put(tx, entryKey(n), v); e != nil {
			return e
		}
		return advance(tx, &m)
	})
	return errors.Join(cause, e)
}

// ProcessOne never sleeps. It queries the exact receipt key before every send,
// including recovery after a lost response/crash. The node loop handles pacing.
// Receipt persistence itself can fail: the next call queries again, not credit.
func (q *Queue) ProcessOne(ctx context.Context, t Transport) error {
	if t == nil {
		return store.ErrConfig
	}
	if !q.mu.TryLock() {
		return ErrBusy
	}
	defer q.mu.Unlock()
	if e := ctx.Err(); e != nil {
		return e
	}
	var m metadata
	var v entry
	e := q.db.View(func(r store.View) error {
		if e := safety.Check(r); e != nil {
			return e
		}
		var e error
		m, e = loadMeta(r, q.account)
		if e != nil {
			return e
		}
		if m.Head == m.Tail {
			return ErrEmpty
		}
		v, e = loadEntry(r, m.Head)
		return e
	})
	if e != nil {
		return e
	}
	if v.Status != "Pending" {
		return ErrState
	}
	if IsLegacy(v.Item.Kind) {
		return q.persist(m.Head, nil, ErrObsolete)
	}
	if q.now().UnixNano() < v.NextAttempt {
		return ErrDeferred
	}
	if e = t.Check(ctx, copyItem(v.Item)); e != nil {
		return q.persist(m.Head, nil, e)
	}
	receipt, found, e := t.Receipt(ctx, copyItem(v.Item))
	if e != nil {
		return q.persist(m.Head, nil, e)
	}
	if !found {
		if e = t.Check(ctx, copyItem(v.Item)); e != nil {
			return q.persist(m.Head, nil, e)
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		receipt, e = t.Submit(ctx, copyItem(v.Item))
		if e != nil {
			return q.persist(m.Head, nil, e)
		}
	}
	if len(receipt) == 0 || len(receipt) > 65536 {
		return q.persist(m.Head, nil, ErrState)
	}
	return q.persist(m.Head, receipt, nil)
}
