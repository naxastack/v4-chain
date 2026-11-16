package store

import (
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	bolt "go.etcd.io/bbolt"
)

type Terminal uint8

const (
	Active Terminal = iota
	Completed
	Failed
	Interrupted
)

type Summary struct {
	Broadcasts, PrivateMessages uint32
	IngressBytes, EgressBytes   uint64
	Frames                      uint32
}
type SessionRecord struct {
	Hash    [32]byte
	Status  Terminal
	Summary Summary
}
type InterruptedSession struct{ ID, ManifestHash [32]byte }
type JournalStats struct{ Records, Bytes, DBBytes uint64 }
type Journal struct {
	db       *bolt.DB
	home     *Home
	limits   manifest.Limits
	once     sync.Once
	closeErr error
}

var sessions = []byte("sessions")
var echoes = []byte("echoes")
var meta = []byte("meta")

func encodeRecord(r SessionRecord) []byte {
	b := make([]byte, 62)
	b[0], b[1] = 1, byte(r.Status)
	copy(b[2:34], r.Hash[:])
	binary.BigEndian.PutUint32(b[34:], r.Summary.Broadcasts)
	binary.BigEndian.PutUint32(b[38:], r.Summary.PrivateMessages)
	binary.BigEndian.PutUint64(b[42:], r.Summary.IngressBytes)
	binary.BigEndian.PutUint64(b[50:], r.Summary.EgressBytes)
	binary.BigEndian.PutUint32(b[58:], r.Summary.Frames)
	return b
}
func decodeRecord(b []byte) (SessionRecord, error) {
	var r SessionRecord
	if len(b) != 62 || b[0] != 1 || b[1] > byte(Interrupted) {
		return r, tss.ErrProtocol
	}
	r.Status = Terminal(b[1])
	copy(r.Hash[:], b[2:34])
	r.Summary = Summary{binary.BigEndian.Uint32(b[34:]), binary.BigEndian.Uint32(b[38:]), binary.BigEndian.Uint64(b[42:]), binary.BigEndian.Uint64(b[50:]), binary.BigEndian.Uint32(b[58:])}
	return r, nil
}

func OpenJournal(path string, l manifest.Limits) (*Journal, error) {
	if err := l.Validate(); err != nil {
		return nil, err
	}
	h, err := OpenHome(path, false)
	if err != nil {
		return nil, err
	}
	existed := true
	f, err := h.open("journal.db", os.O_RDWR)
	if errors.Is(err, os.ErrNotExist) {
		existed = false
		f, err = h.open("journal.db", os.O_RDWR|os.O_CREATE|os.O_EXCL)
	}
	if err != nil {
		h.Close()
		return nil, err
	}
	st, err := f.Stat()
	f.Close()
	if err != nil {
		h.Close()
		return nil, errors.Join(tss.ErrIO, err)
	}
	if existed && st.Size() == 0 {
		h.Close()
		return nil, tss.ErrProtocol
	}
	if st.Size() > 32<<20 {
		h.Close()
		return nil, tss.ErrResource
	}
	db, err := bolt.Open(filepath.Join(path, "journal.db"), 0600, &bolt.Options{NoSync: false, Timeout: 100 * time.Millisecond, OpenFile: func(_ string, flag int, _ os.FileMode) (*os.File, error) {
		return h.open("journal.db", flag&^os.O_CREATE)
	}})
	if err != nil {
		h.Close()
		return nil, errors.Join(tss.ErrIO, err)
	}
	j := &Journal{db: db, home: h, limits: l}
	err = db.Update(func(tx *bolt.Tx) error {
		if tx.Bucket(meta) == nil {
			if existed {
				return tss.ErrProtocol
			}
			for _, name := range [][]byte{meta, sessions, echoes} {
				if _, err := tx.CreateBucket(name); err != nil {
					return err
				}
			}
			if err := tx.Bucket(meta).Put([]byte("format"), []byte{1}); err != nil {
				return err
			}
			return tx.Bucket(meta).Put([]byte("usage"), make([]byte, 16))
		}
		if b := tx.Bucket(meta).Get([]byte("format")); len(b) != 1 || b[0] != 1 {
			return tss.ErrProtocol
		}
		var count, size uint64
		for _, name := range [][]byte{sessions, echoes} {
			b := tx.Bucket(name)
			if b == nil {
				return tss.ErrProtocol
			}
			if err := b.ForEach(func(k, v []byte) error {
				if string(name) == string(sessions) {
					if len(k) != 32 {
						return tss.ErrProtocol
					}
					if _, err := decodeRecord(v); err != nil {
						return err
					}
				} else {
					if len(k) != 64 || len(v) != 32 || tx.Bucket(sessions).Get(k[:32]) == nil {
						return tss.ErrProtocol
					}
				}
				count++
				size += uint64(len(k) + len(v))
				return nil
			}); err != nil {
				return err
			}
		}
		u := tx.Bucket(meta).Get([]byte("usage"))
		if len(u) != 16 || binary.BigEndian.Uint64(u) != count || binary.BigEndian.Uint64(u[8:]) != size {
			return tss.ErrProtocol
		}
		if count > uint64(l.JournalRecords) || size > l.JournalBytes {
			return tss.ErrResource
		}
		return nil
	})
	if err != nil {
		j.Close()
		return nil, errors.Join(tss.ErrIO, err)
	}
	if err := syscall.Fsync(h.fd); err != nil {
		j.Close()
		return nil, errors.Join(tss.ErrIO, err)
	}
	return j, nil
}
func (j *Journal) put(tx *bolt.Tx, bucket, key, value []byte) error {
	b := tx.Bucket(bucket)
	old := b.Get(key)
	u := tx.Bucket(meta).Get([]byte("usage"))
	if len(u) != 16 {
		return tss.ErrProtocol
	}
	count, size := binary.BigEndian.Uint64(u), binary.BigEndian.Uint64(u[8:])
	if old == nil {
		count++
		size += uint64(len(key) + len(value))
	} else {
		size = size - uint64(len(old)) + uint64(len(value))
	}
	if count > uint64(j.limits.JournalRecords) || size > j.limits.JournalBytes {
		return tss.ErrResource
	}
	if err := b.Put(key, value); err != nil {
		return err
	}
	usage := make([]byte, 16)
	binary.BigEndian.PutUint64(usage, count)
	binary.BigEndian.PutUint64(usage[8:], size)
	return tx.Bucket(meta).Put([]byte("usage"), usage)
}
func (j *Journal) ReserveSession(id, hash [32]byte) error {
	if id == ([32]byte{}) || hash == ([32]byte{}) {
		return tss.ErrConfig
	}
	return classifyJournal(j.db.Update(func(tx *bolt.Tx) error {
		if tx.Bucket(sessions).Get(id[:]) != nil {
			return tss.ErrReplay
		}
		return j.put(tx, sessions, id[:], encodeRecord(SessionRecord{Hash: hash, Status: Active}))
	}))
}
func (j *Journal) RecordEcho(id, key, digest [32]byte) error {
	return classifyJournal(j.db.Update(func(tx *bolt.Tx) error {
		r, err := decodeRecord(tx.Bucket(sessions).Get(id[:]))
		if err != nil || r.Status != Active {
			return tss.ErrReplay
		}
		k := append(append([]byte(nil), id[:]...), key[:]...)
		old := tx.Bucket(echoes).Get(k)
		if old != nil {
			if string(old) != string(digest[:]) {
				return tss.ErrConflict
			}
			return nil
		}
		return j.put(tx, echoes, k, digest[:])
	}))
}
func (j *Journal) Finish(id [32]byte, status Terminal, summary Summary) error {
	if status < Completed || status > Interrupted {
		return tss.ErrConfig
	}
	return classifyJournal(j.db.Update(func(tx *bolt.Tx) error {
		r, err := decodeRecord(tx.Bucket(sessions).Get(id[:]))
		if err != nil {
			return err
		}
		if r.Status != Active {
			return tss.ErrReplay
		}
		r.Status = status
		r.Summary = summary
		return j.put(tx, sessions, id[:], encodeRecord(r))
	}))
}
func (j *Journal) Recover() ([]InterruptedSession, error) {
	var recovered []InterruptedSession
	err := j.db.Update(func(tx *bolt.Tx) error {
		var changes []struct {
			k []byte
			r SessionRecord
		}
		if err := tx.Bucket(sessions).ForEach(func(k, v []byte) error {
			r, err := decodeRecord(v)
			if err != nil {
				return err
			}
			if r.Status == Active {
				changes = append(changes, struct {
					k []byte
					r SessionRecord
				}{append([]byte(nil), k...), r})
			}
			return nil
		}); err != nil {
			return err
		}
		for _, c := range changes {
			c.r.Status = Interrupted
			if err := j.put(tx, sessions, c.k, encodeRecord(c.r)); err != nil {
				return err
			}
			var id [32]byte
			copy(id[:], c.k)
			recovered = append(recovered, InterruptedSession{id, c.r.Hash})
		}
		return nil
	})
	return recovered, classifyJournal(err)
}
func (j *Journal) Stats() (JournalStats, error) {
	var s JournalStats
	err := j.db.View(func(tx *bolt.Tx) error {
		u := tx.Bucket(meta).Get([]byte("usage"))
		if len(u) != 16 {
			return tss.ErrProtocol
		}
		s.Records, s.Bytes = binary.BigEndian.Uint64(u), binary.BigEndian.Uint64(u[8:])
		return nil
	})
	if err != nil {
		return s, classifyJournal(err)
	}
	f, err := j.home.open("journal.db", os.O_RDONLY)
	if err != nil {
		return s, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return s, errors.Join(tss.ErrIO, err)
	}
	s.DBBytes = uint64(st.Size())
	if s.DBBytes > 32<<20 {
		return s, tss.ErrResource
	}
	return s, nil
}
func (j *Journal) Lookup(id [32]byte) (SessionRecord, error) {
	var r SessionRecord
	err := j.db.View(func(tx *bolt.Tx) error {
		var err error
		r, err = decodeRecord(tx.Bucket(sessions).Get(id[:]))
		return err
	})
	return r, classifyJournal(err)
}

// FindSession distinguishes absence from corruption or a failed database read.
func (j *Journal) FindSession(id [32]byte) (SessionRecord, bool, error) {
	var record SessionRecord
	found := false
	err := j.db.View(func(tx *bolt.Tx) error {
		raw := tx.Bucket(sessions).Get(id[:])
		if raw == nil {
			return nil
		}
		var err error
		record, err = decodeRecord(raw)
		found = err == nil
		return err
	})
	return record, found, classifyJournal(err)
}
func (j *Journal) Close() error {
	j.once.Do(func() { j.closeErr = errors.Join(j.db.Close(), j.home.Close()) })
	return j.closeErr
}
func classifyJournal(err error) error {
	if err == nil || errors.Is(err, tss.ErrReplay) || errors.Is(err, tss.ErrConflict) || errors.Is(err, tss.ErrResource) || errors.Is(err, tss.ErrProtocol) {
		return err
	}
	return errors.Join(tss.ErrIO, err)
}
