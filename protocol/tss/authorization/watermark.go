package authorization

import (
	"bytes"
	"encoding/binary"
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	bolt "go.etcd.io/bbolt"
	"os"
	"path/filepath"
	"time"
)

// Watermark detects a chain-only rollback across restarts. Rolling back this
// file together with the entire trusted home remains outside its guarantee.
type Watermark struct {
	db      *bolt.DB
	home    *store.Home
	chain   string
	genesis [32]byte
}

func OpenWatermark(path, chain string, genesis [32]byte) (*Watermark, error) {
	h, e := store.OpenHome(path, false)
	if e != nil {
		return nil, e
	}
	fail := func(err error) (*Watermark, error) { h.Close(); return nil, err }
	existed := true
	f, e := h.OpenFile("signing-watermark.db", os.O_RDWR)
	if errors.Is(e, os.ErrNotExist) {
		existed = false
		f, e = h.OpenFile("signing-watermark.db", os.O_RDWR|os.O_CREATE|os.O_EXCL)
	}
	if e != nil {
		return fail(e)
	}
	st, e := f.Stat()
	f.Close()
	if e != nil {
		return fail(e)
	}
	if (existed && st.Size() == 0) || st.Size() > 1<<20 {
		return fail(ErrUnavailable)
	}
	db, e := bolt.Open(filepath.Join(path, "signing-watermark.db"), 0600, &bolt.Options{Timeout: 100 * time.Millisecond, OpenFile: func(_ string, flag int, _ os.FileMode) (*os.File, error) {
		return h.OpenFile("signing-watermark.db", flag&^os.O_CREATE)
	}})
	if e != nil {
		return fail(e)
	}
	w := &Watermark{db: db, home: h, chain: chain, genesis: genesis}
	e = db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte("committed-v1"))
		if bucket == nil {
			if existed {
				return ErrUnavailable
			}
			var e error
			bucket, e = tx.CreateBucket([]byte("committed-v1"))
			if e != nil {
				return e
			}
			if e = bucket.Put([]byte("chain"), []byte(chain)); e != nil {
				return e
			}
			return bucket.Put([]byte("genesis"), genesis[:])
		}
		if !bytes.Equal(bucket.Get([]byte("chain")), []byte(chain)) || !bytes.Equal(bucket.Get([]byte("genesis")), genesis[:]) {
			return ErrUnavailable
		}
		return nil
	})
	if e != nil {
		w.Close()
		return nil, e
	}
	return w, nil
}
func (w *Watermark) Check(v View) error {
	if v.ChainID != w.chain || v.Genesis != w.genesis || v.Height < 1 || v.CommitID == ([32]byte{}) {
		return ErrUnavailable
	}
	return w.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte("committed-v1"))
		if b == nil {
			return ErrUnavailable
		}
		old := b.Get([]byte("tip"))
		if old != nil {
			if len(old) != 40 {
				return ErrUnavailable
			}
			h := binary.BigEndian.Uint64(old[:8])
			if uint64(v.Height) < h || (uint64(v.Height) == h && !bytes.Equal(old[8:], v.CommitID[:])) {
				return ErrUnavailable
			}
			if uint64(v.Height) == h {
				return nil
			}
		}
		raw := make([]byte, 40)
		binary.BigEndian.PutUint64(raw, uint64(v.Height))
		copy(raw[8:], v.CommitID[:])
		return b.Put([]byte("tip"), raw)
	})
}
func (w *Watermark) Close() error { return errors.Join(w.db.Close(), w.home.Close()) }
