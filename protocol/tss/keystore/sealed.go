// Package keystore owns encrypted, node-local DKG material. The wrapping key in
// the same home protects accidental disclosure, NOT a compromised same-UID user
// or rollback of a complete home backup. It is a validation store, not a KMS.
package keystore

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	bolt "go.etcd.io/bbolt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const MaxPlaintext = 65536
const maxLogical = 8 << 20

var secrets = []byte("secrets")
var metadata = []byte("metadata")

type Store struct {
	db       *bolt.DB
	home     *store.Home
	aead     cipher.AEAD
	once     sync.Once
	closeErr error
	random   io.Reader
}

// Open refuses an existing database with a missing/invalid wrapping key. Failed
// partial initialization requires inspection; it never silently replaces keys.
func Open(path string) (*Store, error) {
	h, e := store.OpenHome(path, false)
	if e != nil {
		return nil, e
	}
	fail := func(e error) (*Store, error) { _ = h.Close(); return nil, e }
	dbFile, e := h.OpenFile("root.db", os.O_RDWR)
	existed := true
	if errors.Is(e, os.ErrNotExist) {
		existed = false
	} else if e != nil {
		return fail(e)
	}
	if existed {
		st, e := dbFile.Stat()
		_ = dbFile.Close()
		if e != nil {
			return fail(e)
		}
		if st.Size() == 0 {
			return fail(tss.ErrProtocol)
		}
		if st.Size() > 32<<20 {
			return fail(tss.ErrResource)
		}
	}
	kf, e := h.OpenFile("wrapping.key", os.O_RDONLY)
	if errors.Is(e, os.ErrNotExist) && !existed {
		kf, e = h.OpenFile("wrapping.key", os.O_WRONLY|os.O_CREATE|os.O_EXCL)
		if e != nil {
			return fail(e)
		}
		key := make([]byte, 32)
		if _, e = rand.Read(key); e != nil {
			_ = kf.Close()
			return fail(tss.ErrIO)
		}
		n, w := kf.Write(key)
		s := kf.Sync()
		c := kf.Close()
		clear(key)
		if n != 32 || errors.Join(w, s, c) != nil {
			return fail(tss.ErrIO)
		}
		if e = h.Sync(); e != nil {
			return fail(tss.ErrIO)
		}
		kf, e = h.OpenFile("wrapping.key", os.O_RDONLY)
	}
	if e != nil {
		return fail(e)
	}
	key, e := io.ReadAll(io.LimitReader(kf, 33))
	ce := kf.Close()
	if e != nil || ce != nil || len(key) != 32 {
		clear(key)
		return fail(tss.ErrIO)
	}
	block, e := aes.NewCipher(key)
	clear(key)
	if e != nil {
		return fail(tss.ErrIO)
	}
	aead, e := cipher.NewGCM(block)
	if e != nil {
		return fail(tss.ErrIO)
	}
	if !existed {
		f, e := h.OpenFile("root.db", os.O_RDWR|os.O_CREATE|os.O_EXCL)
		if e != nil {
			return fail(e)
		}
		if e = errors.Join(f.Sync(), f.Close(), h.Sync()); e != nil {
			return fail(tss.ErrIO)
		}
	}
	db, e := bolt.Open(filepath.Join(path, "root.db"), 0600, &bolt.Options{NoSync: false, Timeout: 100 * time.Millisecond, OpenFile: func(_ string, flags int, _ os.FileMode) (*os.File, error) {
		return h.OpenFile("root.db", flags&^os.O_CREATE)
	}})
	if e != nil {
		return fail(tss.ErrIO)
	}
	s := &Store{db: db, home: h, aead: aead, random: rand.Reader}
	e = db.Update(func(tx *bolt.Tx) error {
		meta := tx.Bucket(metadata)
		if meta == nil {
			if existed {
				return tss.ErrProtocol
			}
			var e error
			meta, e = tx.CreateBucket(metadata)
			if e != nil {
				return e
			}
			if _, e = tx.CreateBucket(secrets); e != nil {
				return e
			}
			// The authenticated sentinel verifies the key on EVERY subsequent open,
			// even before there is a root candidate or authentication secret.
			sentinel, e := s.seal([]byte("store-key/v1"), []byte("naxa/tss/store-key/v1"))
			if e != nil {
				return e
			}
			if e = meta.Put([]byte("format"), []byte{1}); e != nil {
				return e
			}
			return meta.Put([]byte("key-check"), sentinel)
		}
		if !bytes.Equal(meta.Get([]byte("format")), []byte{1}) || tx.Bucket(secrets) == nil {
			return tss.ErrProtocol
		}
		plain, e := s.open(meta.Get([]byte("key-check")), []byte("naxa/tss/store-key/v1"))
		if e != nil || !bytes.Equal(plain, []byte("store-key/v1")) {
			return tss.ErrAuth
		}
		var total int
		count := 0
		e = tx.Bucket(secrets).ForEach(func(k, v []byte) error {
			if len(k) == 0 || len(k) > 128 || len(v) > 128<<10 || v == nil {
				return tss.ErrProtocol
			}
			total += len(k) + len(v)
			count++
			return nil
		})
		if e != nil {
			return e
		}
		if total > maxLogical || count > 17 {
			return tss.ErrResource
		}
		return nil
	})
	if e != nil {
		_ = s.Close()
		return nil, e
	}
	return s, nil
}
func (s *Store) Close() error {
	s.once.Do(func() { s.closeErr = errors.Join(s.db.Close(), s.home.Close()) })
	return s.closeErr
}
func (s *Store) seal(plain, aad []byte) ([]byte, error) {
	if len(plain) > MaxPlaintext {
		return nil, tss.ErrResource
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, e := io.ReadFull(s.random, nonce); e != nil {
		return nil, tss.ErrIO
	}
	return s.aead.Seal(nonce, nonce, plain, aad), nil
}
func (s *Store) open(raw, aad []byte) ([]byte, error) {
	n := s.aead.NonceSize()
	if len(raw) < n+s.aead.Overhead() || len(raw) > MaxPlaintext+n+s.aead.Overhead() {
		return nil, tss.ErrAuth
	}
	p, e := s.aead.Open(nil, raw[:n], raw[n:], aad)
	if e != nil {
		return nil, tss.ErrAuth
	}
	return p, nil
}

// Binding is authenticated independently of the encrypted payload. Different
// record kinds, node identities, roots, epochs, and public roots cannot swap.
type Binding struct {
	Kind               uint16
	NetworkID          [32]byte
	NodeID, PeerID     string
	RootID             [32]byte
	Epoch              uint64
	N, RequiredSigners uint16
	PublicDigest       [32]byte
}

func (b Binding) aad() ([]byte, error) {
	if b.Kind < 1 || b.Kind > 2 || len(b.NodeID) == 0 || len(b.NodeID) > 64 || len(b.PeerID) == 0 || len(b.PeerID) > 128 {
		return nil, tss.ErrConfig
	}
	var out bytes.Buffer
	out.WriteString("naxa/tss/root/sealed/v1")
	_ = binary.Write(&out, binary.BigEndian, uint16(1))
	_ = binary.Write(&out, binary.BigEndian, b.Kind)
	out.Write(b.NetworkID[:])
	for _, v := range []string{b.NodeID, b.PeerID} {
		_ = binary.Write(&out, binary.BigEndian, uint32(len(v)))
		out.WriteString(v)
	}
	out.Write(b.RootID[:])
	_ = binary.Write(&out, binary.BigEndian, b.Epoch)
	_ = binary.Write(&out, binary.BigEndian, b.N)
	_ = binary.Write(&out, binary.BigEndian, b.RequiredSigners)
	out.Write(b.PublicDigest[:])
	return out.Bytes(), nil
}
func recordKey(b Binding) []byte {
	if b.Kind == 1 {
		return []byte("auth")
	}
	return append([]byte("root/"), b.RootID[:]...)
}

// PutSecretOnce is an atomic no-overwrite primitive. Root state transitions use
// their own transaction; they must not be composed from separate Get/Put calls.
func (s *Store) PutSecretOnce(b Binding, plain []byte) error {
	aad, e := b.aad()
	if e != nil {
		return e
	}
	sealed, e := s.seal(plain, aad)
	if e != nil {
		return e
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(secrets)
		key := recordKey(b)
		if bucket.Get(key) != nil {
			return tss.ErrConflict
		}
		count, total, rootCount := 0, 0, 0
		e := bucket.ForEach(func(k, v []byte) error {
			count++
			total += len(k) + len(v)
			if bytes.HasPrefix(k, []byte("root/")) {
				rootCount++
			}
			return nil
		})
		if e != nil {
			return e
		}
		if count >= 17 || total+len(key)+len(sealed) > maxLogical {
			return tss.ErrResource
		}
		if b.Kind == 2 && rootCount >= 16 {
			return tss.ErrResource
		}
		return bucket.Put(key, sealed)
	})
}
func (s *Store) Secret(b Binding) ([]byte, error) {
	aad, e := b.aad()
	if e != nil {
		return nil, e
	}
	var plain []byte
	e = s.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(secrets).Get(recordKey(b))
		if raw == nil {
			return tss.ErrConfig
		}
		var e error
		plain, e = s.open(raw, aad)
		return e
	})
	return plain, e
}
