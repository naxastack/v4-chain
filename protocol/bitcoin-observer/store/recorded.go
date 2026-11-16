package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/leveldb"
)

// OpenRecordedExisting is an offline migration/audit port. It acquires the same
// exclusive LevelDB lock as Open and uses the recorded config, never a guessed
// replacement. It does not issue business KV updates or create a missing DB.
func OpenRecordedExisting(path string) (*Store, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, ErrConfig
	}
	for p := path; ; p = filepath.Dir(p) {
		info, e := os.Lstat(p)
		if e != nil {
			return nil, e
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, ErrConfig
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	current, e := os.Lstat(filepath.Join(path, "CURRENT"))
	if e != nil {
		return nil, e
	}
	if !current.Mode().IsRegular() || current.Size() == 0 {
		return nil, ErrCorrupt
	}
	db, e := leveldb.Open(path)
	if e != nil {
		return nil, e
	}
	var m metadata
	e = db.View(func(r kv.Reader) error {
		b, e := r.Get(metaKey)
		if e != nil {
			return e
		}
		if len(b) == 0 || len(b) > 2048 {
			return ErrCorrupt
		}
		decoder := json.NewDecoder(bytes.NewReader(b))
		decoder.DisallowUnknownFields()
		if e = decoder.Decode(&m); e != nil {
			return ErrCorrupt
		}
		if e = decoder.Decode(new(any)); e != io.EOF {
			return ErrCorrupt
		}
		if m.Format != 1 || m.Config.validate() != nil {
			return ErrCorrupt
		}
		return nil
	})
	if e != nil {
		return nil, errors.Join(e, db.Close())
	}
	s, e := newStore(db, m.Config)
	if e != nil {
		return nil, errors.Join(e, db.Close())
	}
	return s, nil
}
func (s *Store) RecordedConfig() (Config, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if e := s.health(); e != nil {
		return Config{}, e
	}
	return s.meta.Config, nil
}

// ForEach streams owned data keys/values in byte order, excluding storage
// metadata. It is callback-scoped and stops immediately on a visitor error.
// Callbacks must not reenter this Store; another independent target Store may
// be updated by an offline migration while the source snapshot remains held.
func (v View) ForEach(prefix []byte, visit func([]byte, []byte) error) error {
	if len(prefix) > 512 || visit == nil {
		return ErrConfig
	}
	full := append(bytes.Clone(dataPrefix), prefix...)
	return v.reader.ForEach(full, func(k, b []byte) error {
		if !bytes.HasPrefix(k, full) || len(k) <= len(dataPrefix) || len(k) > len(dataPrefix)+512 || len(b) == 0 {
			return ErrCorrupt
		}
		return visit(bytes.Clone(k[len(dataPrefix):]), b)
	})
}
