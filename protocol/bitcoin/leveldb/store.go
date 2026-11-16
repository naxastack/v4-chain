// Package leveldb adapts synchronous LevelDB batches to the Bitcoin storage port.
// It is for isolated processes; an SDK keeper must use the SDK transaction store.
package leveldb

import (
	"bytes"
	"errors"
	"sort"
	"sync"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	db "github.com/syndtr/goleveldb/leveldb"
	"github.com/syndtr/goleveldb/leveldb/opt"
	"github.com/syndtr/goleveldb/leveldb/util"
)

type Store struct {
	mu     sync.RWMutex
	db     *db.DB
	closed bool
}

func Open(path string) (*Store, error) {
	d, e := db.OpenFile(path, &opt.Options{ErrorIfMissing: false})
	if e != nil {
		return nil, e
	}
	return &Store{db: d}, nil
}
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return s.db.Close()
}

type reader struct{ s *db.Snapshot }

func (r reader) Get(key []byte) ([]byte, error) {
	v, e := r.s.Get(key, nil)
	if errors.Is(e, db.ErrNotFound) {
		return nil, nil
	}
	return v, e
}
func (r reader) SeekLE(prefix, upper []byte) ([]byte, []byte, error) {
	it := r.s.NewIterator(util.BytesPrefix(prefix), nil)
	defer it.Release()
	ok := it.Seek(upper)
	if !ok {
		ok = it.Last()
	} else if bytes.Compare(it.Key(), upper) > 0 {
		ok = it.Prev()
	}
	if !ok {
		return nil, nil, it.Error()
	}
	return bytes.Clone(it.Key()), bytes.Clone(it.Value()), it.Error()
}
func (r reader) ForEach(prefix []byte, visit func([]byte, []byte) error) error {
	it := r.s.NewIterator(util.BytesPrefix(prefix), nil)
	defer it.Release()
	for it.Next() {
		if e := visit(append([]byte(nil), it.Key()...), append([]byte(nil), it.Value()...)); e != nil {
			return e
		}
	}
	return it.Error()
}
func (s *Store) View(fn func(kv.Reader) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return db.ErrClosed
	}
	snapshot, e := s.db.GetSnapshot()
	if e != nil {
		return e
	}
	defer snapshot.Release()
	return fn(reader{snapshot})
}

type writer struct {
	base    reader
	batch   *db.Batch
	pending map[string][]byte
}

// ForEach includes staged writes/deletes, like Get. Import/audit code must not
// mistake a namespace populated earlier in this transaction for an empty one.
func (w *writer) ForEach(prefix []byte, visit func([]byte, []byte) error) error {
	values := make(map[string][]byte)
	for k, v := range w.pending {
		if bytes.HasPrefix([]byte(k), prefix) {
			values[k] = bytes.Clone(v)
		}
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	i := 0
	emit := func(k string) error {
		if values[k] == nil {
			return nil
		}
		return visit([]byte(k), bytes.Clone(values[k]))
	}
	if err := w.base.ForEach(prefix, func(k, v []byte) error {
		for i < len(keys) && keys[i] < string(k) {
			if err := emit(keys[i]); err != nil {
				return err
			}
			i++
		}
		if i < len(keys) && keys[i] == string(k) {
			err := emit(keys[i])
			i++
			return err
		}
		return visit(k, v)
	}); err != nil {
		return err
	}
	for ; i < len(keys); i++ {
		if err := emit(keys[i]); err != nil {
			return err
		}
	}
	return nil
}

func (w *writer) Get(key []byte) ([]byte, error) {
	if v, ok := w.pending[string(key)]; ok {
		return append([]byte(nil), v...), nil
	}
	return w.base.Get(key)
}
func (w *writer) Put(key, value []byte) error {
	if len(key) == 0 || len(value) == 0 {
		return errors.New("empty storage key/value")
	}
	w.pending[string(key)] = append([]byte(nil), value...)
	w.batch.Put(key, value)
	return nil
}
func (w *writer) Delete(key []byte) error {
	if len(key) == 0 {
		return errors.New("empty storage key")
	}
	w.pending[string(key)] = nil
	w.batch.Delete(key)
	return nil
}
func (s *Store) Update(fn func(kv.Writer) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return db.ErrClosed
	}
	snapshot, e := s.db.GetSnapshot()
	if e != nil {
		return e
	}
	defer snapshot.Release()
	w := &writer{base: reader{snapshot}, batch: new(db.Batch), pending: make(map[string][]byte)}
	if e = fn(w); e != nil {
		return e
	}
	return s.db.Write(w.batch, &opt.WriteOptions{Sync: true})
}
