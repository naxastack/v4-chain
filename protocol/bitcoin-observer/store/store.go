// Package store is the local atomic persistence foundation for the observer.
// It does not define scan checkpoints, certification scopes or wire messages.
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"sync"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
)

var (
	ErrConfig    = errors.New("invalid observer storage configuration")
	ErrCorrupt   = errors.New("observer storage audit failed")
	ErrClosed    = errors.New("observer storage closed")
	ErrConflict  = errors.New("stale observer storage revision")
	ErrBudget    = errors.New("observer storage logical budget exceeded")
	ErrUncertain = errors.New("observer commit uncertain; close and audit on reopen")
)
var metaKey = []byte("observer/v1/meta")
var dataPrefix = []byte("observer/v1/data/")

// Limits bound logical records and a staged batch, NOT filesystem allocation.
// A deployment must separately supply a persistent kernel-limited volume.
type Limits struct {
	MaxRecords                             uint32
	MaxBytes, MaxValueBytes, MaxBatchBytes uint64
	MaxBatchOps                            uint32
}
type Config struct {
	Domain [32]byte
	Limits Limits
}

func (c Config) validate() error {
	l := c.Limits
	if c.Domain == ([32]byte{}) || l.MaxRecords == 0 || l.MaxBytes == 0 || l.MaxBytes > 1<<30 || l.MaxValueBytes == 0 || l.MaxValueBytes > 8<<20 || l.MaxValueBytes > l.MaxBytes || l.MaxBatchBytes == 0 || l.MaxBatchBytes > 32<<20 || l.MaxBatchOps == 0 || l.MaxBatchOps > 100000 {
		return ErrConfig
	}
	return nil
}

type metadata struct {
	Format   uint32
	Config   Config
	Revision uint64
	Records  uint32
	Bytes    uint64
}
type backend interface {
	kv.Store
	Close() error
}
type Store struct {
	mu                sync.RWMutex
	db                backend
	meta              metadata
	closed, uncertain bool
	closeErr          error
}

// Open owns one dedicated DB. It never deletes/repairs existing state or changes
// the domain/limits to make a rejected database open successfully.
func Open(path string, c Config) (*Store, error) {
	if e := c.validate(); e != nil {
		return nil, e
	}
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, ErrConfig
	}
	for p := path; ; p = filepath.Dir(p) {
		info, e := os.Lstat(p)
		if e != nil && !os.IsNotExist(e) {
			return nil, e
		}
		if e == nil && info.Mode()&os.ModeSymlink != 0 {
			return nil, ErrConfig
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	db, e := leveldb.Open(path)
	if e != nil {
		return nil, e
	}
	s, e := newStore(db, c)
	if e != nil {
		return nil, errors.Join(e, db.Close())
	}
	return s, nil
}
func newStore(db backend, c Config) (*Store, error) {
	if e := c.validate(); e != nil {
		return nil, e
	}
	s := &Store{db: db}
	empty := true
	var raw []byte
	var count uint32
	var size uint64
	e := db.View(func(r kv.Reader) error {
		var e error
		raw, e = r.Get(metaKey)
		if e != nil {
			return e
		}
		return r.ForEach(nil, func(k, v []byte) error {
			empty = false
			if bytes.Equal(k, metaKey) {
				return nil
			}
			if !bytes.HasPrefix(k, dataPrefix) || len(k) <= len(dataPrefix) || len(k) > len(dataPrefix)+512 || len(v) == 0 || uint64(len(v)) > c.Limits.MaxValueBytes {
				return ErrCorrupt
			}
			count++
			size += uint64(len(k) - len(dataPrefix) + len(v))
			if count > c.Limits.MaxRecords || size > c.Limits.MaxBytes {
				return ErrCorrupt
			}
			return nil
		})
	})
	if e != nil {
		return nil, errors.Join(ErrCorrupt, e)
	}
	if empty {
		s.meta = metadata{Format: 1, Config: c}
		b, _ := json.Marshal(s.meta)
		if e = db.Update(func(w kv.Writer) error { return w.Put(metaKey, b) }); e != nil {
			return nil, e
		}
		return s, nil
	}
	if len(raw) == 0 || len(raw) > 2048 {
		return nil, ErrCorrupt
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e = d.Decode(&s.meta); e != nil {
		return nil, errors.Join(ErrCorrupt, e)
	}
	if e = d.Decode(new(any)); e != io.EOF {
		return nil, ErrCorrupt
	}
	if s.meta.Format != 1 || s.meta.Records != count || s.meta.Bytes != size {
		return nil, ErrCorrupt
	}
	if s.meta.Config != c {
		return nil, ErrConfig
	}
	return s, nil
}
func (s *Store) health() error {
	if s.closed {
		return ErrClosed
	}
	if s.uncertain {
		return ErrUncertain
	}
	return nil
}

type View struct {
	Revision uint64
	Records  uint32
	Bytes    uint64
	reader   kv.Reader
}

func key(k []byte) ([]byte, error) {
	if len(k) == 0 || len(k) > 512 {
		return nil, ErrConfig
	}
	return append(append([]byte(nil), dataPrefix...), k...), nil
}
func (v View) Get(k []byte) ([]byte, error) {
	p, e := key(k)
	if e != nil {
		return nil, e
	}
	b, e := v.reader.Get(p)
	return bytes.Clone(b), e
}

// SeekLE performs a bounded version lookup within the observer data namespace.
// It is only available on an immutable View, never a staged transaction.
func (v View) SeekLE(prefix, upper []byte) ([]byte, []byte, error) {
	p, e := key(prefix)
	if e != nil {
		return nil, nil, e
	}
	u, e := key(upper)
	if e != nil {
		return nil, nil, e
	}
	r, ok := v.reader.(kv.OrderedReader)
	if !ok {
		return nil, nil, ErrConfig
	}
	k, b, e := r.SeekLE(p, u)
	if e != nil || k == nil {
		return nil, nil, e
	}
	if !bytes.HasPrefix(k, p) {
		return nil, nil, ErrCorrupt
	}
	return bytes.Clone(k[len(dataPrefix):]), bytes.Clone(b), nil
}

// View holds one consistent snapshot. Callbacks must not reenter the Store or
// retain the reader; returned Get values are owned by the caller.
func (s *Store) View(fn func(View) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if e := s.health(); e != nil {
		return e
	}
	if fn == nil {
		return ErrConfig
	}
	return s.db.View(func(r kv.Reader) error { return fn(View{s.meta.Revision, s.meta.Records, s.meta.Bytes, r}) })
}

// Tx is callback-scoped. It must not be retained or used by another goroutine.
type Tx struct {
	writer       kv.Writer
	limits       Limits
	records      uint32
	size, staged uint64
	ops          uint32
	err          error
}

func (t *Tx) Get(k []byte) ([]byte, error) {
	if t.err != nil {
		return nil, t.err
	}
	p, e := key(k)
	if e != nil {
		return nil, t.fail(e)
	}
	b, e := t.writer.Get(p)
	if e != nil {
		return nil, t.fail(e)
	}
	return bytes.Clone(b), nil
}
func (t *Tx) fail(e error) error {
	if t.err == nil {
		t.err = e
	}
	return t.err
}
func (t *Tx) mutate(k, v []byte, remove bool) error {
	if t.err != nil {
		return t.err
	}
	p, e := key(k)
	if e != nil {
		return t.fail(e)
	}
	if !remove && (len(v) == 0 || uint64(len(v)) > t.limits.MaxValueBytes) {
		return t.fail(ErrBudget)
	}
	t.ops++
	t.staged += uint64(len(k) + len(v))
	if t.ops > t.limits.MaxBatchOps || t.staged > t.limits.MaxBatchBytes {
		return t.fail(ErrBudget)
	}
	old, e := t.writer.Get(p)
	if e != nil {
		return t.fail(e)
	}
	n, size := t.records, t.size
	if old != nil {
		cost := uint64(len(k) + len(old))
		if n == 0 || size < cost {
			return t.fail(ErrCorrupt)
		}
		n--
		size -= cost
	}
	if !remove {
		n++
		size += uint64(len(k) + len(v))
	}
	if n > t.limits.MaxRecords || size > t.limits.MaxBytes {
		return t.fail(ErrBudget)
	}
	if remove {
		e = t.writer.Delete(p)
	} else {
		e = t.writer.Put(p, v)
	}
	if e != nil {
		return t.fail(e)
	}
	t.records, t.size = n, size
	return nil
}
func (t *Tx) Put(k, v []byte) error { return t.mutate(k, v, false) }
func (t *Tx) Delete(k []byte) error { return t.mutate(k, nil, true) }

// Update writes all staged records and the revision in the existing LevelDB
// adapter's single Sync=true batch. A revision is NOT a Bitcoin scan watermark.
// A callback/budget rejection rolls back; uncertain backend results poison the
// instance, including reads, until Close and a fresh audited Open.
func (s *Store) Update(expected uint64, fn func(*Tx) error) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.health(); e != nil {
		return 0, e
	}
	if fn == nil {
		return 0, ErrConfig
	}
	if expected != s.meta.Revision {
		return 0, ErrConflict
	}
	if expected == math.MaxUint64 {
		return 0, ErrBudget
	}
	var callbackErr error
	prepared := false
	next := s.meta
	e := s.db.Update(func(w kv.Writer) error {
		tx := &Tx{writer: w, limits: s.meta.Config.Limits, records: s.meta.Records, size: s.meta.Bytes}
		callbackErr = fn(tx)
		if callbackErr == nil {
			callbackErr = tx.err
		}
		if callbackErr != nil {
			return callbackErr
		}
		next.Revision++
		next.Records, next.Bytes = tx.records, tx.size
		b, err := json.Marshal(next)
		if err != nil {
			callbackErr = err
			return err
		}
		if err = w.Put(metaKey, b); err != nil {
			callbackErr = err
			return err
		}
		prepared = true
		return nil
	})
	if e != nil {
		if prepared || callbackErr == nil {
			s.uncertain = true
			return 0, errors.Join(ErrUncertain, e)
		}
		return 0, e
	}
	if !prepared {
		s.uncertain = true
		return 0, ErrUncertain
	}
	s.meta = next
	return next.Revision, nil
}
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.closed {
		s.closed = true
		s.closeErr = s.db.Close()
	}
	return s.closeErr
}
