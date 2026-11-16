package keystore

import (
	"bytes"
	"encoding/json"
	"io"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	bolt "go.etcd.io/bbolt"
)

var operationRecords = []byte("crypto-operations-v1")
var operationLocks = []byte("crypto-root-locks-v1")

const maxOperationRecords = 4096

type operationRecord struct {
	Root, Session, Binding [32]byte
	Epoch                  uint64
	Kind, State            string
}

func readOperation(raw []byte) (operationRecord, error) {
	var r operationRecord
	if len(raw) == 0 || len(raw) > 1024 {
		return r, tss.ErrProtocol
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&r) != nil {
		return r, tss.ErrProtocol
	}
	var extra interface{}
	if dec.Decode(&extra) != io.EOF {
		return r, tss.ErrProtocol
	}
	if r.Root == ([32]byte{}) || r.Session == ([32]byte{}) || r.Binding == ([32]byte{}) || r.Epoch == 0 || (r.Kind != "sign" && r.Kind != "maintenance") {
		return r, tss.ErrProtocol
	}
	switch r.State {
	case "reserved", "uncertain", "completed", "failed":
	default:
		return r, tss.ErrProtocol
	}
	return r, nil
}
func putOperation(b *bolt.Bucket, r operationRecord) error {
	raw, err := json.Marshal(r)
	if err != nil || len(raw) > 1024 {
		return tss.ErrResource
	}
	return b.Put(r.Session[:], raw)
}
func activeOperationEpoch(tx *bolt.Tx, root [32]byte) (uint64, error) {
	if b := tx.Bucket(currentEpochs); b != nil && b.Get(root[:]) != nil {
		r, err := epochDecode(b.Get(root[:]))
		if err != nil {
			return 0, err
		}
		if r.State != "active" {
			return 0, tss.ErrConflict
		}
		p, err := r.History.Current()
		if err != nil {
			return 0, err
		}
		if p.RootID != root {
			return 0, tss.ErrAuth
		}
		return p.Epoch, nil
	}
	b := tx.Bucket(roots)
	if b == nil {
		return 0, tss.ErrConfig
	}
	record, err := decodeRecord(b.Get(root[:]))
	if err != nil {
		return 0, err
	}
	if record.State != Active {
		return 0, tss.ErrConflict
	}
	public, err := dkg.DecodePublicRoot(record.Public)
	if err != nil {
		return 0, err
	}
	return public.Epoch, nil
}

// reserveOperation commits both a permanent, one-use session tombstone and an
// exclusive root lock before a caller may create a signing nonce or maintenance
// contribution. No private nonce or protocol share is stored in this ledger.
func (s *Store) reserveOperation(root [32]byte, epoch uint64, session, binding [32]byte, kind string) error {
	if root == ([32]byte{}) || session == ([32]byte{}) || binding == ([32]byte{}) || epoch == 0 {
		return tss.ErrConfig
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		records, err := tx.CreateBucketIfNotExists(operationRecords)
		if err != nil {
			return err
		}
		if records.Get(session[:]) != nil {
			return tss.ErrReplay
		}
		if records.Stats().KeyN >= maxOperationRecords {
			return tss.ErrResource
		}
		active, err := activeOperationEpoch(tx, root)
		if err != nil {
			return err
		}
		if active != epoch {
			return tss.ErrConflict
		}
		locks, err := tx.CreateBucketIfNotExists(operationLocks)
		if err != nil {
			return err
		}
		if locks.Get(root[:]) != nil {
			return tss.ErrConflict
		}
		r := operationRecord{Root: root, Epoch: epoch, Session: session, Binding: binding, Kind: kind, State: "reserved"}
		if err := putOperation(records, r); err != nil {
			return err
		}
		return locks.Put(root[:], session[:])
	})
}
func (s *Store) ReserveSign(root [32]byte, epoch uint64, session, binding [32]byte) error {
	return s.reserveOperation(root, epoch, session, binding, "sign")
}
func (s *Store) BeginMaintenance(root [32]byte, epoch uint64, session, binding [32]byte) error {
	return s.reserveOperation(root, epoch, session, binding, "maintenance")
}

// FinishSign must commit before returning a public signature. Unknown/crashed
// sessions cannot later be promoted to success. Repeating the same terminal
// result is harmless and never unlocks a newer operation's root lock.
func (s *Store) FinishSign(root, session [32]byte, success bool) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		records := tx.Bucket(operationRecords)
		locks := tx.Bucket(operationLocks)
		if records == nil || locks == nil {
			return tss.ErrConfig
		}
		r, err := readOperation(records.Get(session[:]))
		if err != nil {
			return err
		}
		if r.Kind != "sign" || r.Root != root {
			return tss.ErrAuth
		}
		terminal := "failed"
		if success {
			terminal = "completed"
		}
		if r.State == terminal {
			return nil
		}
		if r.State != "reserved" || !bytes.Equal(locks.Get(root[:]), session[:]) {
			return tss.ErrConflict
		}
		r.State = terminal
		if err := putOperation(records, r); err != nil {
			return err
		}
		return locks.Delete(root[:])
	})
}

// RecoverOperations consumes abandoned signing sessions permanently. Since
// nonce state is not persisted, it cannot resume an old signing protocol.
// Maintenance locks remain frozen until their original certificate is handled
// by the maintenance recovery path; a timeout is not proof of non-activation.
func (s *Store) RecoverOperations() error {
	return s.db.Update(func(tx *bolt.Tx) error {
		records := tx.Bucket(operationRecords)
		if records == nil {
			return nil
		}
		if records.Stats().KeyN > maxOperationRecords {
			return tss.ErrResource
		}
		locks := tx.Bucket(operationLocks)
		if locks == nil {
			return tss.ErrProtocol
		}
		var keys [][]byte
		if err := records.ForEach(func(k, v []byte) error {
			if len(k) != 32 || v == nil {
				return tss.ErrProtocol
			}
			keys = append(keys, bytes.Clone(k))
			return nil
		}); err != nil {
			return err
		}
		for _, key := range keys {
			r, err := readOperation(records.Get(key))
			if err != nil || !bytes.Equal(key, r.Session[:]) {
				return tss.ErrProtocol
			}
			if r.State != "reserved" {
				continue
			}
			if !bytes.Equal(locks.Get(r.Root[:]), r.Session[:]) {
				return tss.ErrProtocol
			}
			r.State = "uncertain"
			if err := putOperation(records, r); err != nil {
				return err
			}
			if r.Kind == "sign" {
				if err := locks.Delete(r.Root[:]); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// CheckSignCapacity runs before starting a multi-input job. Historical session
// records are permanent and must never be pruned to make room for new nonces.
func (s *Store) CheckSignCapacity(needed int) error {
	if needed < 0 || needed > 16 {
		return tss.ErrConfig
	}
	return s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(operationRecords)
		count := 0
		if b != nil {
			count = b.Stats().KeyN
		}
		if count > maxOperationRecords-needed {
			return tss.ErrResource
		}
		return nil
	})
}
