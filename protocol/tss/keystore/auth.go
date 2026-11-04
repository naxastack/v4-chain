package keystore

import (
	"bytes"
	"crypto/rand"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/math/sample"
	bolt "go.etcd.io/bbolt"
)

func authBinding(network [32]byte, node string, id *store.Identity) Binding {
	return Binding{Kind: 1, NetworkID: network, NodeID: node, PeerID: id.PeerID()}
}

// InitAuth creates one independent secp256k1 authentication secret in this
// worker's encrypted store. It is neither its network key nor a BTC key share.
func (s *Store) InitAuth(network [32]byte, node string, id *store.Identity) (dkg.AuthDescriptor, error) {
	if id == nil {
		return dkg.AuthDescriptor{}, tss.ErrConfig
	}
	secret := sample.ScalarUnit(rand.Reader, curve.Secp256k1{})
	raw, e := secret.MarshalBinary()
	if e != nil {
		return dkg.AuthDescriptor{}, tss.ErrProtocol
	}
	defer clear(raw)
	if e = s.PutSecretOnce(authBinding(network, node, id), raw); e != nil {
		return dkg.AuthDescriptor{}, e
	}
	return s.Auth(network, node, id)
}
func (s *Store) Auth(network [32]byte, node string, id *store.Identity) (dkg.AuthDescriptor, error) {
	if id == nil {
		return dkg.AuthDescriptor{}, tss.ErrConfig
	}
	raw, e := s.Secret(authBinding(network, node, id))
	if e != nil {
		return dkg.AuthDescriptor{}, e
	}
	defer clear(raw)
	if len(raw) != 32 {
		return dkg.AuthDescriptor{}, tss.ErrProtocol
	}
	secret := curve.Secp256k1{}.NewScalar()
	if e = secret.UnmarshalBinary(raw); e != nil || secret.IsZero() {
		return dkg.AuthDescriptor{}, tss.ErrProtocol
	}
	point, e := secret.ActOnBase().MarshalBinary()
	if e != nil || len(point) != 33 {
		return dkg.AuthDescriptor{}, tss.ErrProtocol
	}
	var p [33]byte
	copy(p[:], point)
	desc := id.Descriptor()
	return dkg.SignAuth(network, node, id.PeerID(), desc.IdentityPublic, p, id)
}
func (s *Store) CheckAuth(expected dkg.AuthDescriptor, id *store.Identity) error {
	actual, e := s.Auth(expected.NetworkID, expected.NodeID, id)
	if e != nil {
		return e
	}
	if actual != expected || !bytes.Equal(actual.Signature[:], expected.Signature[:]) {
		return tss.ErrAuth
	}
	return nil
}
func (s *Store) CanStartDKG() error {
	return s.db.View(func(tx *bolt.Tx) error {
		for _, name := range [][]byte{currentEpochs, pendingEpochs} {
			if b := tx.Bucket(name); b != nil && b.Stats().KeyN != 0 {
				return tss.ErrConflict
			}
		}
		b := tx.Bucket(roots)
		if b != nil && b.Stats().KeyN != 0 {
			return tss.ErrConflict
		}
		return nil
	})
}

// WithAuthSecret lends only this node's authentication material to its owner.
// The borrowed bytes must not be retained, logged, or sent to a coordinator.
func (s *Store) WithAuthSecret(network [32]byte, node string, id *store.Identity, fn func([]byte) error) error {
	if id == nil || fn == nil {
		return tss.ErrConfig
	}
	if _, e := s.Auth(network, node, id); e != nil {
		return e
	}
	raw, e := s.Secret(authBinding(network, node, id))
	if e != nil {
		return e
	}
	defer clear(raw)
	return fn(raw)
}
