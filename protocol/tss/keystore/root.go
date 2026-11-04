package keystore

import (
	"bytes"
	"encoding/json"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/wire"
	"github.com/fxamacker/cbor/v2"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
	bolt "go.etcd.io/bbolt"
	"io"
)

type RootState string

const (
	Prepared  RootState = "prepared"
	Uncertain RootState = "uncertain"
	Active    RootState = "active"
)

var roots = []byte("roots")

type rootRecord struct {
	State        RootState
	Binding      Binding
	Public       []byte
	SealedConfig []byte
	Vote         []byte
	Certificate  []byte
}
type RootStatus struct {
	State       RootState
	Root        dkg.PublicRoot
	Certificate []byte
	KeygenCount uint32
}

func configMatches(cfg *frost.Config, r dkg.PublicRoot, local uint16) error {
	if local < 1 || local > r.N || cfg == nil || cfg.PrivateShare == nil || cfg.PublicKey == nil || cfg.VerificationShares == nil || len(cfg.VerificationShares.Points) != int(r.N) || cfg.Threshold != int(r.RequiredSigners)-1 || !bytes.Equal(cfg.ChainKey, r.ChainCode[:]) {
		return tss.ErrAuth
	}
	id, e := manifest.SDKPartyID(local)
	if e != nil || !bytes.Equal([]byte(cfg.ID), id[:]) {
		return tss.ErrAuth
	}
	point, e := cfg.PublicKey.MarshalBinary()
	if e != nil || !bytes.Equal(point, r.RootPoint[:]) {
		return tss.ErrAuth
	}
	for _, v := range r.VerificationShares {
		id, e := manifest.SDKPartyID(v.Slot)
		if e != nil {
			return e
		}
		p := cfg.VerificationShares.Points[party.ID(string(id[:]))]
		if p == nil {
			return tss.ErrAuth
		}
		raw, e := p.MarshalBinary()
		if e != nil || !bytes.Equal(raw, v.Point[:]) {
			return tss.ErrAuth
		}
	}
	own, e := cfg.PrivateShare.ActOnBase().MarshalBinary()
	if e != nil || !bytes.Equal(own, r.VerificationShares[local-1].Point[:]) {
		return tss.ErrAuth
	}
	return nil
}
func rootBinding(r dkg.PublicRoot, local uint16) (Binding, error) {
	digest, e := r.Digest()
	if e != nil {
		return Binding{}, e
	}
	if local < 1 || local > r.N {
		return Binding{}, tss.ErrAuth
	}
	v := r.Members[local-1]
	return Binding{Kind: 2, NetworkID: r.NetworkID, NodeID: v.NodeID, PeerID: v.PeerID, RootID: r.RootID, Epoch: r.Epoch, N: r.N, RequiredSigners: r.RequiredSigners, PublicDigest: digest}, nil
}
func decodeRecord(raw []byte) (rootRecord, error) {
	var r rootRecord
	if len(raw) == 0 || len(raw) > 128<<10 {
		return r, tss.ErrProtocol
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(&r); e != nil {
		return r, tss.ErrProtocol
	}
	canonical, e := json.Marshal(r)
	if e != nil || !bytes.Equal(canonical, raw) {
		return r, tss.ErrProtocol
	}
	if r.State != Prepared && r.State != Uncertain && r.State != Active {
		return r, tss.ErrProtocol
	}
	return r, nil
}

// Prepare atomically stores the candidate, authenticated secret, public root,
// and durable vote intent. No caller may sign a vote before this returns nil.
func (s *Store) Prepare(r dkg.PublicRoot, local uint16, cfg *frost.Config) error {
	if e := configMatches(cfg, r, local); e != nil {
		return e
	}
	b, e := rootBinding(r, local)
	if e != nil {
		return e
	}
	aad, e := b.aad()
	if e != nil {
		return e
	}
	plain, e := cbor.Marshal(cfg)
	if e != nil {
		return tss.ErrProtocol
	}
	defer clear(plain)
	sealed, e := s.seal(plain, aad)
	if e != nil {
		return e
	}
	pub, e := r.Canonical()
	if e != nil {
		return e
	}
	rec := rootRecord{State: Prepared, Binding: b, Public: pub, SealedConfig: sealed}
	raw, e := json.Marshal(rec)
	if e != nil || len(raw) > 128<<10 {
		return tss.ErrResource
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		bucket, e := tx.CreateBucketIfNotExists(roots)
		if e != nil {
			return e
		}
		// T03 admits exactly one initial root. Prepared/uncertain/active all block
		// another initial DKG, even if a fresh manifest/session is supplied.
		if bucket.Stats().KeyN != 0 {
			old, e := decodeRecord(bucket.Get(r.RootID[:]))
			if e != nil || old.State != Prepared || old.Binding != b || !bytes.Equal(old.Public, pub) {
				return tss.ErrConflict
			}
			previous, e := s.open(old.SealedConfig, aad)
			if e != nil {
				return e
			}
			defer clear(previous)
			stored, e := decodeConfig(previous, r, local)
			if e != nil {
				return e
			}
			if !stored.PrivateShare.Equal(cfg.PrivateShare) {
				return tss.ErrConflict
			}
			return nil
		}
		return bucket.Put(r.RootID[:], raw)
	})
}

// PersistVote is called AFTER Prepare and BEFORE any network publication.
// An already persisted original vote is immutable, including its sequence.
func (s *Store) PersistVote(m manifest.Manifest, root [32]byte, f wire.Frame) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(roots)
		if bucket == nil {
			return tss.ErrConfig
		}
		rec, e := decodeRecord(bucket.Get(root[:]))
		if e != nil {
			return e
		}
		if rec.State != Prepared {
			return tss.ErrConflict
		}
		r, e := dkg.DecodePublicRoot(rec.Public)
		if e != nil {
			return e
		}
		member, ok := m.Route(f.Header.SenderSlot)
		if !ok || member.NodeID != rec.Binding.NodeID || member.PeerID != rec.Binding.PeerID {
			return tss.ErrAuth
		}
		if e = dkg.ValidatePrepared(m, r, f); e != nil {
			return e
		}
		raw, e := f.Bytes()
		if e != nil {
			return e
		}
		if rec.Vote != nil {
			if bytes.Equal(rec.Vote, raw) {
				return nil
			}
			return tss.ErrConflict
		}
		rec.Vote = raw
		encoded, e := json.Marshal(rec)
		if e != nil {
			return tss.ErrProtocol
		}
		return bucket.Put(root[:], encoded)
	})
}
func (s *Store) Activate(c dkg.ActivationCertificate) error {
	raw, e := c.Canonical()
	if e != nil {
		return e
	}
	pub, e := c.Root.Canonical()
	if e != nil {
		return e
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		if b := tx.Bucket(currentEpochs); b != nil && b.Get(c.Root.RootID[:]) != nil {
			return tss.ErrConflict
		}
		bucket := tx.Bucket(roots)
		if bucket == nil {
			return tss.ErrConfig
		}
		rec, e := decodeRecord(bucket.Get(c.Root.RootID[:]))
		if e != nil {
			return e
		}
		if !bytes.Equal(rec.Public, pub) {
			return tss.ErrConflict
		}
		if len(rec.Vote) == 0 {
			return tss.ErrConflict
		}
		local := 0
		for i, v := range c.Root.Members {
			if v.NodeID == rec.Binding.NodeID && v.PeerID == rec.Binding.PeerID {
				local = i + 1
			}
		}
		if local == 0 {
			return tss.ErrAuth
		}
		// A public certificate cannot substitute for an intact local share.
		// Re-authenticate/decode the durable candidate in the same transaction
		// before changing state or treating an existing activation as healthy.
		binding, e := rootBinding(c.Root, uint16(local))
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
		_, e = decodeConfig(plain, c.Root, uint16(local))
		clear(plain)
		if e != nil {
			return e
		}
		vote, e := c.Prepared[local-1].Bytes()
		if e != nil || !bytes.Equal(vote, rec.Vote) {
			return tss.ErrConflict
		}
		if rec.State == Active {
			if bytes.Equal(rec.Certificate, raw) {
				return nil
			}
			return tss.ErrConflict
		}
		rec.State = Active
		rec.Certificate = raw
		encoded, e := json.Marshal(rec)
		if e != nil || len(encoded) > 128<<10 {
			return tss.ErrResource
		}
		return bucket.Put(c.Root.RootID[:], encoded)
	})
}
func (s *Store) Status(root [32]byte) (RootStatus, error) {
	var status RootStatus
	e := s.db.View(func(tx *bolt.Tx) error {
		if b := tx.Bucket(currentEpochs); b != nil && b.Get(root[:]) != nil {
			return tss.ErrConflict
		}
		b := tx.Bucket(roots)
		if b == nil {
			return tss.ErrConfig
		}
		rec, e := decodeRecord(b.Get(root[:]))
		if e != nil {
			return e
		}
		r, e := dkg.DecodePublicRoot(rec.Public)
		if e != nil {
			return e
		}
		status = RootStatus{State: rec.State, Root: r, Certificate: bytes.Clone(rec.Certificate), KeygenCount: 0}
		return nil
	})
	return status, e
}
func (s *Store) LoadActive(root [32]byte, local uint16) (*frost.Config, error) {
	var cfg *frost.Config
	e := s.db.View(func(tx *bolt.Tx) error {
		if b := tx.Bucket(currentEpochs); b != nil && b.Get(root[:]) != nil {
			return tss.ErrConflict
		}
		b := tx.Bucket(roots)
		if b == nil {
			return tss.ErrConfig
		}
		rec, e := decodeRecord(b.Get(root[:]))
		if e != nil {
			return e
		}
		if rec.State != Active {
			return tss.ErrConflict
		}
		r, e := dkg.DecodePublicRoot(rec.Public)
		if e != nil {
			return e
		}
		binding, e := rootBinding(r, local)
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
		cfg, e = decodeConfig(plain, r, local)
		return e
	})
	if e != nil {
		return nil, e
	}
	return cfg, nil
}

func decodeConfig(plain []byte, r dkg.PublicRoot, local uint16) (*frost.Config, error) {
	if len(plain) == 0 || len(plain) > MaxPlaintext {
		return nil, tss.ErrResource
	}
	// Group-aware initialization is mandatory for decoding curve interfaces.
	cfg := frost.EmptyConfig(curve.Secp256k1{})
	mode, e := (cbor.DecOptions{DupMapKey: cbor.DupMapKeyEnforcedAPF, MaxArrayElements: 16, MaxMapPairs: 16, MaxNestedLevels: 8, IndefLength: cbor.IndefLengthForbidden, TagsMd: cbor.TagsForbidden, ExtraReturnErrors: cbor.ExtraDecErrorUnknownField}).DecMode()
	if e != nil {
		return nil, tss.ErrProtocol
	}
	dec := mode.NewDecoder(bytes.NewReader(plain))
	if e = dec.Decode(cfg); e != nil {
		return nil, tss.ErrProtocol
	}
	var trailing any
	if dec.Decode(&trailing) != io.EOF {
		return nil, tss.ErrProtocol
	}
	if e = configMatches(cfg, r, local); e != nil {
		return nil, e
	}
	return cfg, nil
}

// Recover validates every record and encrypted candidate before changing state.
// A partial validation failure rolls back the ENTIRE recovery transaction.
func (s *Store) Recover() error {
	return s.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(roots)
		if bucket == nil {
			return nil
		}
		if bucket.Stats().KeyN > 16 {
			return tss.ErrResource
		}
		updates := map[string][]byte{}
		e := bucket.ForEach(func(k, raw []byte) error {
			if len(k) != 32 {
				return tss.ErrProtocol
			}
			rec, e := decodeRecord(raw)
			if e != nil {
				return e
			}
			r, e := dkg.DecodePublicRoot(rec.Public)
			if e != nil || !bytes.Equal(k, r.RootID[:]) {
				return tss.ErrProtocol
			}
			local := uint16(0)
			for _, m := range r.Members {
				if m.NodeID == rec.Binding.NodeID && m.PeerID == rec.Binding.PeerID {
					local = m.Slot
				}
			}
			binding, e := rootBinding(r, local)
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
			_, e = decodeConfig(plain, r, local)
			clear(plain)
			if e != nil {
				return e
			}
			if rec.State == Active {
				cert, e := dkg.DecodeActivation(rec.Certificate)
				if e != nil {
					return e
				}
				pub, e := cert.Root.Canonical()
				if e != nil || !bytes.Equal(pub, rec.Public) {
					return tss.ErrConflict
				}
			}
			if rec.State == Prepared {
				rec.State = Uncertain
				encoded, e := json.Marshal(rec)
				if e != nil {
					return tss.ErrProtocol
				}
				updates[string(k)] = encoded
			}
			return nil
		})
		if e != nil {
			return e
		}
		for k, v := range updates {
			if e = bucket.Put([]byte(k), v); e != nil {
				return e
			}
		}
		return nil
	})
}
