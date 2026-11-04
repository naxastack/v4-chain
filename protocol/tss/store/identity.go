package store

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"syscall"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
)

// Identity contains one node's local network key, never a BTC key or share.
// It deliberately has no exported serializable fields.
type Identity struct {
	key    crypto.PrivKey
	id     peer.ID
	public [32]byte
}
type Descriptor struct {
	PeerID         string
	IdentityPublic [32]byte
}

func identityFromKey(key crypto.PrivKey) (*Identity, error) {
	id, err := peer.IDFromPrivateKey(key)
	if err != nil {
		return nil, err
	}
	pub, err := key.GetPublic().Raw()
	if err != nil || len(pub) != 32 {
		return nil, tss.ErrConfig
	}
	i := &Identity{key: key, id: id}
	copy(i.public[:], pub)
	return i, nil
}
func InitIdentity(home string) (*Identity, error) {
	h, err := OpenHome(home, true)
	if err != nil {
		return nil, err
	}
	defer h.Close()
	f, err := h.open("identity.key", os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return nil, err
	}
	key, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		f.Close()
		return nil, errors.Join(tss.ErrIO, err)
	}
	raw, err := key.Raw()
	if err != nil || len(raw) != 64 {
		f.Close()
		return nil, tss.ErrConfig
	}
	_, w := f.Write(raw)
	s := f.Sync()
	c := f.Close()
	d := syscall.Fsync(h.fd)
	if err := errors.Join(w, s, c, d); err != nil {
		return nil, errors.Join(tss.ErrIO, err)
	}
	return identityFromKey(key)
}
func LoadIdentity(home string) (*Identity, error) {
	h, err := OpenHome(home, false)
	if err != nil {
		return nil, err
	}
	defer h.Close()
	f, err := h.open("identity.key", os.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, 65))
	if err != nil || len(raw) != 64 {
		return nil, fmtIdentityError(err)
	}
	key, err := crypto.UnmarshalEd25519PrivateKey(raw)
	if err != nil {
		return nil, fmtIdentityError(err)
	}
	return identityFromKey(key)
}
func fmtIdentityError(err error) error              { return errors.Join(tss.ErrConfig, err) }
func (i *Identity) PeerID() string                  { return i.id.String() }
func (i *Identity) Descriptor() Descriptor          { return Descriptor{i.id.String(), i.public} }
func (i *Identity) Sign(raw []byte) ([]byte, error) { return i.key.Sign(raw) }

// Libp2pKey is for the node-owned transport, never for a coordinator/report.
func (i *Identity) Libp2pKey() crypto.PrivKey { return i.key }
