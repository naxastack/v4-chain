package keystore

import (
	"bytes"
	"encoding/json"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	bridge "github.com/dydxprotocol/v4-chain/protocol/tss/maintenance/kyber"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"github.com/fxamacker/cbor/v2"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
	bolt "go.etcd.io/bbolt"
	"io"
)

var currentEpochs = []byte("current-epochs-v1")
var pendingEpochs = []byte("pending-epochs-v1")

type EpochStatus struct {
	History maintenance.History
	State   string
	Blocked bool
}
type epochRecord struct {
	State, Node string
	History     maintenance.History
	Manifest    manifest.Manifest
	Candidate   *maintenance.PublicContext
	Binding     Binding
	Sealed      []byte
	Vote        []byte
}

func epochDecode(raw []byte) (epochRecord, error) {
	var r epochRecord
	if e := maintenance.Decode(raw, &r, 1<<20); e != nil {
		return r, e
	}
	if r.State != "reserved" && r.State != "prepared" && r.State != "uncertain" && r.State != "active" && r.State != "retired" {
		return r, tss.ErrProtocol
	}
	if r.Node == "" {
		return r, tss.ErrAuth
	}
	if _, e := r.History.Canonical(); e != nil {
		return r, e
	}
	return r, nil
}
func putEpoch(b *bolt.Bucket, root [32]byte, r epochRecord) error {
	if _, e := r.History.Canonical(); e != nil {
		return e
	}
	raw, e := json.Marshal(r)
	if e != nil || len(raw) > 1<<20 {
		return tss.ErrResource
	}
	if b.Get(root[:]) == nil && b.Stats().KeyN >= 16 {
		return tss.ErrResource
	}
	return b.Put(root[:], raw)
}

func initialHistory(tx *bolt.Tx, root [32]byte) (maintenance.History, error) {
	b := tx.Bucket(roots)
	if b == nil {
		return maintenance.History{}, tss.ErrConfig
	}
	r, e := decodeRecord(b.Get(root[:]))
	if e != nil {
		return maintenance.History{}, e
	}
	if r.State != Active {
		return maintenance.History{}, tss.ErrConflict
	}
	c, e := dkg.DecodeActivation(r.Certificate)
	if e != nil {
		return maintenance.History{}, e
	}
	if c.Root.RootID != root {
		return maintenance.History{}, tss.ErrAuth
	}
	return maintenance.History{Initial: c}, nil
}
func currentHistory(tx *bolt.Tx, root [32]byte) (maintenance.History, string, error) {
	b := tx.Bucket(currentEpochs)
	if b != nil && b.Get(root[:]) != nil {
		r, e := epochDecode(b.Get(root[:]))
		if e != nil {
			return maintenance.History{}, "", e
		}
		return r.History, r.State, nil
	}
	h, e := initialHistory(tx, root)
	return h, "active", e
}
func sameHistory(a, b maintenance.History) bool {
	x, e := a.Canonical()
	if e != nil {
		return false
	}
	y, e := b.Canonical()
	return e == nil && bytes.Equal(x, y)
}
func epochBinding(p maintenance.PublicContext, node string) (Binding, uint16, error) {
	digest, e := maintenance.Digest(p)
	if e != nil {
		return Binding{}, 0, e
	}
	for _, m := range p.Committee.Members {
		if m.NodeID == node {
			return Binding{Kind: 2, NetworkID: p.NetworkID, NodeID: node, PeerID: m.PeerID, RootID: p.RootID, Epoch: p.Epoch, N: uint16(len(p.Shares)), RequiredSigners: p.Required, PublicDigest: digest}, m.Slot, nil
		}
	}
	return Binding{}, 0, tss.ErrAuth
}
func decodeEpochConfig(plain []byte, p maintenance.PublicContext, slot uint16) (*frost.Config, error) {
	if len(plain) == 0 || len(plain) > MaxPlaintext {
		return nil, tss.ErrResource
	}
	cfg := frost.EmptyConfig(curve.Secp256k1{})
	mode, e := (cbor.DecOptions{DupMapKey: cbor.DupMapKeyEnforcedAPF, MaxArrayElements: 16, MaxMapPairs: 16, MaxNestedLevels: 8, IndefLength: cbor.IndefLengthForbidden, TagsMd: cbor.TagsForbidden, ExtraReturnErrors: cbor.ExtraDecErrorUnknownField}).DecMode()
	if e != nil {
		return nil, tss.ErrProtocol
	}
	dec := mode.NewDecoder(bytes.NewReader(plain))
	if dec.Decode(cfg) != nil {
		return nil, tss.ErrProtocol
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return nil, tss.ErrProtocol
	}
	if _, e = bridge.ImportLocal(p, slot, cfg); e != nil {
		return nil, e
	}
	return cfg, nil
}

// BeginEpoch persists an exclusive maintenance reservation before contributions.
// A new receiver may join using the original signed history, never old shares.
func (s *Store) BeginEpoch(m manifest.Manifest, h maintenance.History, node string) error {
	old, e := h.Current()
	if e != nil {
		return e
	}
	if len(h.Steps) >= maintenance.MaxEpochs {
		return tss.ErrResource
	}
	if e = m.ValidateTransport(); e != nil {
		return e
	}
	if m.Operation != manifest.Refresh && m.Operation != manifest.Reshare {
		return tss.ErrOperationNotImplemented
	}
	if old.NetworkID != m.NetworkID || old.Epoch != m.OldEpoch || !bytes.Equal(old.RootPoint[:], m.RootPoint) || !bytes.Equal(old.ChainCode[:], m.ChainCode) {
		return tss.ErrConflict
	}
	a, _ := json.Marshal(old.Committee)
	b, _ := json.Marshal(m.Old)
	if !bytes.Equal(a, b) {
		return tss.ErrAuth
	}
	var role manifest.RoleMember
	found := false
	for _, r := range m.Participants {
		if r.NodeID == node {
			role = r
			found = true
		}
	}
	if !found {
		return tss.ErrAuth
	}
	hash, e := m.Digest()
	if e != nil {
		return e
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		if existing, state, err := currentHistory(tx, old.RootID); err == nil {
			if len(existing.Steps) > len(h.Steps) {
				return tss.ErrConflict
			}
			prefix := h
			prefix.Steps = prefix.Steps[:len(existing.Steps)]
			if !sameHistory(existing, prefix) {
				return tss.ErrConflict
			}
			if role.OldDealer && state != "active" {
				return tss.ErrConflict
			}
		} else if role.OldDealer {
			return err
		} else {
			if b := tx.Bucket(currentEpochs); b != nil && b.Get(old.RootID[:]) != nil {
				return err
			}
			if b := tx.Bucket(roots); b != nil && b.Get(old.RootID[:]) != nil {
				return err
			}
		}
		if role.OldDealer {
			current, state, e := currentHistory(tx, old.RootID)
			if e != nil {
				return e
			}
			if state != "active" || !sameHistory(current, h) {
				return tss.ErrConflict
			}
		}
		records, e := tx.CreateBucketIfNotExists(operationRecords)
		if e != nil {
			return e
		}
		if records.Get(m.SessionID[:]) != nil {
			return tss.ErrReplay
		}
		if records.Stats().KeyN >= maxOperationRecords {
			return tss.ErrResource
		}
		locks, e := tx.CreateBucketIfNotExists(operationLocks)
		if e != nil {
			return e
		}
		if locks.Get(old.RootID[:]) != nil {
			return tss.ErrConflict
		}
		pending, e := tx.CreateBucketIfNotExists(pendingEpochs)
		if e != nil {
			return e
		}
		if pending.Get(old.RootID[:]) != nil {
			return tss.ErrConflict
		}
		if e = putOperation(records, operationRecord{Root: old.RootID, Session: m.SessionID, Binding: hash, Epoch: old.Epoch, Kind: "maintenance", State: "reserved"}); e != nil {
			return e
		}
		if e = locks.Put(old.RootID[:], m.SessionID[:]); e != nil {
			return e
		}
		return putEpoch(pending, old.RootID, epochRecord{State: "reserved", Node: node, History: h, Manifest: m})
	})
}

func (s *Store) PrepareEpoch(root, session [32]byte, next maintenance.PublicContext, cfg *frost.Config) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(pendingEpochs)
		if b == nil {
			return tss.ErrConfig
		}
		r, e := epochDecode(b.Get(root[:]))
		if e != nil {
			return e
		}
		if r.Manifest.SessionID != session || r.State != "reserved" {
			return tss.ErrConflict
		}
		old, e := r.History.Current()
		if e != nil {
			return e
		}
		if e = maintenance.ValidateTransition(r.Manifest, old, next); e != nil {
			return e
		}
		receiver := false
		for _, role := range r.Manifest.Participants {
			if role.NodeID == r.Node {
				receiver = role.NewReceiver
			}
		}
		if receiver {
			binding, slot, e := epochBinding(next, r.Node)
			if e != nil {
				return e
			}
			if _, e = bridge.ImportLocal(next, slot, cfg); e != nil {
				return e
			}
			plain, e := cbor.Marshal(cfg)
			if e != nil || len(plain) > MaxPlaintext {
				return tss.ErrProtocol
			}
			defer clear(plain)
			aad, e := binding.aad()
			if e != nil {
				return e
			}
			sealed, e := s.seal(plain, aad)
			if e != nil {
				return e
			}
			r.Binding = binding
			r.Sealed = sealed
		} else if cfg != nil {
			return tss.ErrAuth
		}
		r.State = "prepared"
		r.Candidate = &next
		return putEpoch(b, root, r)
	})
}
func (s *Store) PersistEpochVote(root, session [32]byte, f wire.Frame) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(pendingEpochs)
		if b == nil {
			return tss.ErrConfig
		}
		r, e := epochDecode(b.Get(root[:]))
		if e != nil {
			return e
		}
		if r.Manifest.SessionID != session || r.State != "prepared" || r.Candidate == nil {
			return tss.ErrConflict
		}
		old, e := r.History.Current()
		if e != nil {
			return e
		}
		member, ok := r.Manifest.Route(f.Header.SenderSlot)
		if !ok || member.NodeID != r.Node {
			return tss.ErrAuth
		}
		if e = maintenance.ValidateVote(r.Manifest, old, *r.Candidate, f); e != nil {
			return e
		}
		raw, e := f.Bytes()
		if e != nil {
			return e
		}
		if r.Vote != nil {
			if bytes.Equal(r.Vote, raw) {
				return nil
			}
			return tss.ErrConflict
		}
		r.Vote = raw
		return putEpoch(b, root, r)
	})
}

func (s *Store) ActivateEpoch(c maintenance.Certificate) error {
	cert, e := c.Canonical()
	if e != nil {
		return e
	}
	root := c.Next.RootID
	return s.db.Update(func(tx *bolt.Tx) error {
		current, e := tx.CreateBucketIfNotExists(currentEpochs)
		if e != nil {
			return e
		}
		if raw := current.Get(root[:]); raw != nil {
			existing, e := epochDecode(raw)
			if e != nil {
				return e
			}
			if len(existing.History.Steps) > 0 {
				last, e := existing.History.Steps[len(existing.History.Steps)-1].Canonical()
				if e != nil {
					return e
				}
				if bytes.Equal(last, cert) {
					return nil
				}
			}
		}
		pending := tx.Bucket(pendingEpochs)
		if pending == nil {
			return tss.ErrConflict
		}
		r, e := epochDecode(pending.Get(root[:]))
		if e != nil {
			return e
		}
		if r.State != "prepared" && r.State != "uncertain" || r.Candidate == nil || r.Vote == nil {
			return tss.ErrConflict
		}
		hash, e := c.Manifest.Digest()
		if e != nil {
			return e
		}
		bound, e := r.Manifest.Digest()
		if e != nil || hash != bound {
			return tss.ErrAuth
		}
		old, e := r.History.Current()
		if e != nil {
			return e
		}
		a, e := maintenance.Digest(old)
		if e != nil {
			return e
		}
		b, e := maintenance.Digest(c.Old)
		if e != nil || a != b {
			return tss.ErrConflict
		}
		a, e = maintenance.Digest(*r.Candidate)
		if e != nil {
			return e
		}
		b, e = maintenance.Digest(c.Next)
		if e != nil || a != b {
			return tss.ErrConflict
		}
		own := false
		for _, vote := range c.Prepared {
			member, _ := c.Manifest.Route(vote.Header.SenderSlot)
			if member.NodeID == r.Node {
				raw, e := vote.Bytes()
				if e != nil || !bytes.Equal(raw, r.Vote) {
					return tss.ErrConflict
				}
				own = true
			}
		}
		if !own {
			return tss.ErrAuth
		}
		locks := tx.Bucket(operationLocks)
		records := tx.Bucket(operationRecords)
		if locks == nil || records == nil || !bytes.Equal(locks.Get(root[:]), c.Manifest.SessionID[:]) {
			return tss.ErrConflict
		}
		operation, e := readOperation(records.Get(c.Manifest.SessionID[:]))
		if e != nil {
			return e
		}
		if operation.Kind != "maintenance" || operation.Root != root || operation.Binding != hash || operation.Epoch != old.Epoch || (operation.State != "reserved" && operation.State != "uncertain") {
			return tss.ErrConflict
		}
		r.History.Steps = append(r.History.Steps, c)
		r.State = "retired"
		for _, role := range c.Manifest.Participants {
			if role.NodeID == r.Node && role.NewReceiver {
				r.State = "active"
			}
		}
		if r.State == "active" {
			if e = s.validateEpochSecret(r, c.Next); e != nil {
				return e
			}
		} else if r.Sealed != nil {
			return tss.ErrConflict
		}
		r.Candidate = nil
		r.Vote = nil
		if e = putEpoch(current, root, r); e != nil {
			return e
		}
		if e = pending.Delete(root[:]); e != nil {
			return e
		}
		operation.State = "completed"
		if e = putOperation(records, operation); e != nil {
			return e
		}
		return locks.Delete(root[:])
	})
}
func (s *Store) validateEpochSecret(r epochRecord, p maintenance.PublicContext) error {
	binding, slot, e := epochBinding(p, r.Node)
	if e != nil || binding != r.Binding {
		return tss.ErrAuth
	}
	aad, e := binding.aad()
	if e != nil {
		return e
	}
	plain, e := s.open(r.Sealed, aad)
	if e != nil {
		return e
	}
	defer clear(plain)
	_, e = decodeEpochConfig(plain, p, slot)
	return e
}

func (s *Store) LoadCurrent(root [32]byte, node string) (maintenance.History, *frost.Config, error) {
	var h maintenance.History
	var cfg *frost.Config
	e := s.db.View(func(tx *bolt.Tx) error {
		var state string
		var e error
		h, state, e = currentHistory(tx, root)
		if e != nil {
			return e
		}
		if state != "active" {
			return tss.ErrConflict
		}
		p, e := h.Current()
		if e != nil || p.RootID != root {
			return tss.ErrAuth
		}
		if b := tx.Bucket(currentEpochs); b != nil && b.Get(root[:]) != nil {
			r, e := epochDecode(b.Get(root[:]))
			if e != nil {
				return e
			}
			binding, slot, e := epochBinding(p, node)
			if e != nil || binding != r.Binding || r.Node != node {
				return tss.ErrAuth
			}
			aad, e := binding.aad()
			if e != nil {
				return e
			}
			plain, e := s.open(r.Sealed, aad)
			if e != nil {
				return e
			}
			defer clear(plain)
			cfg, e = decodeEpochConfig(plain, p, slot)
			return e
		}
		rec, e := decodeRecord(tx.Bucket(roots).Get(root[:]))
		if e != nil {
			return e
		}
		slot := uint16(0)
		for _, m := range h.Initial.Root.Members {
			if m.NodeID == node {
				slot = m.Slot
			}
		}
		binding, e := rootBinding(h.Initial.Root, slot)
		if e != nil || binding != rec.Binding {
			return tss.ErrAuth
		}
		aad, e := binding.aad()
		if e != nil {
			return e
		}
		plain, e := s.open(rec.SealedConfig, aad)
		if e != nil {
			return e
		}
		defer clear(plain)
		cfg, e = decodeConfig(plain, h.Initial.Root, slot)
		return e
	})
	if e != nil {
		return maintenance.History{}, nil, e
	}
	return h, cfg, nil
}

// RecoverEpochs never unlocks an uncertain transition. Only its complete
// original activation certificate can advance it, including after a crash.
func (s *Store) RecoverEpochs() error {
	return s.db.Update(func(tx *bolt.Tx) error {
		for _, name := range [][]byte{currentEpochs, pendingEpochs} {
			b := tx.Bucket(name)
			if b == nil {
				continue
			}
			if b.Stats().KeyN > 16 {
				return tss.ErrResource
			}
			updates := map[string]epochRecord{}
			if e := b.ForEach(func(k, raw []byte) error {
				if len(k) != 32 || raw == nil {
					return tss.ErrProtocol
				}
				r, e := epochDecode(raw)
				if e != nil {
					return e
				}
				p, e := r.History.Current()
				if e != nil || !bytes.Equal(k, p.RootID[:]) {
					return tss.ErrAuth
				}
				if bytes.Equal(name, currentEpochs) {
					if r.State != "active" && r.State != "retired" {
						return tss.ErrProtocol
					}
					if r.State == "active" {
						if e = s.validateEpochSecret(r, p); e != nil {
							return e
						}
					} else if r.Sealed != nil {
						return tss.ErrProtocol
					}
				} else {
					if r.State != "reserved" && r.State != "prepared" && r.State != "uncertain" {
						return tss.ErrProtocol
					}
					if r.Candidate != nil {
						if e = maintenance.ValidateTransition(r.Manifest, p, *r.Candidate); e != nil {
							return e
						}
						if r.Sealed != nil {
							if e = s.validateEpochSecret(r, *r.Candidate); e != nil {
								return e
							}
						}
					}
					r.State = "uncertain"
					updates[string(k)] = r
				}
				return nil
			}); e != nil {
				return e
			}
			for k, r := range updates {
				var root [32]byte
				copy(root[:], k)
				if e := putEpoch(b, root, r); e != nil {
					return e
				}
			}
		}
		return nil
	})
}

// CurrentStatus is public-only. Initial DKG status is deliberately not reused
// to describe a maintained root or a retired node as still active in epoch 1.
func (s *Store) CurrentStatus(root [32]byte) (EpochStatus, error) {
	var status EpochStatus
	e := s.db.View(func(tx *bolt.Tx) error {
		h, state, e := currentHistory(tx, root)
		if e != nil {
			return e
		}
		status = EpochStatus{History: h, State: state}
		if b := tx.Bucket(currentEpochs); b != nil && b.Get(root[:]) != nil {
			r, e := epochDecode(b.Get(root[:]))
			if e != nil {
				return e
			}
			if state == "active" {
				p, e := h.Current()
				if e != nil {
					return e
				}
				if e = s.validateEpochSecret(r, p); e != nil {
					return e
				}
			}
		}
		if b := tx.Bucket(operationLocks); b != nil && b.Get(root[:]) != nil {
			status.Blocked = true
		}
		return nil
	})
	if e != nil {
		return EpochStatus{}, e
	}
	return status, nil
}
