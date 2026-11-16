package keeper

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

// TSSNetworkID binds public ceremonies to this chain, Bitcoin network and wallet.
// Length prefixes prevent ambiguous concatenation. No secret state is read.
func TSSNetworkID(chain string, genesis, wallet []byte) [32]byte {
	h := sha256.New()
	h.Write([]byte("naxa/tss/chain-wallet/v1"))
	for _, b := range [][]byte{[]byte(chain), genesis, wallet} {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(b)))
		h.Write(n[:])
		h.Write(b)
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// VerifyTSSManifest validates the native public protocol configuration before
// the keeper authorizes it. Matching the old committee needs committed state
// checks in the keeper in addition to this next-committee comparison.
func VerifyTSSManifest(chain string, t types.TSSCeremony) error {
	if chain == "" || len(chain) > 128 {
		return errors.New("missing TSS chain domain")
	}
	if e := t.ValidateAuthorization(); e != nil {
		return e
	}
	m, e := manifest.Decode(t.Manifest)
	if e != nil {
		return e
	}
	// Maintenance workers have their own transition validation. The initial
	// DKG runtime gate intentionally does not admit Refresh or Reshare.
	if e = m.ValidateTransport(); e != nil {
		return e
	}
	if m.NetworkID != TSSNetworkID(chain, t.Next.BitcoinGenesis, t.WalletId) || !bytes.Equal(m.SessionID[:], t.SessionId) || m.Attempt != t.Attempt {
		return errors.New("TSS task manifest domain mismatch")
	}
	operation := map[string]manifest.Operation{"DKG": manifest.DKG, "Refresh": manifest.Refresh, "Reshare": manifest.Reshare}[t.Operation]
	if m.Operation != operation || m.Next.RequiredSigners != uint16(t.Next.RequiredSigners) || len(m.Next.Members) != len(t.Next.Members) {
		return errors.New("TSS manifest committee mismatch")
	}
	var auth []dkg.AuthDescriptor
	for i, p := range t.Next.Members {
		n := m.Next.Members[i]
		if n.NodeID != p.NodeId || uint32(n.Slot) != p.Slot || n.PeerID != p.PeerId || !bytes.Equal(n.IdentityPublic[:], p.IdentityPublic) || !bytes.Equal(n.DKGAuthPublic, p.DkgAuthPublic) || len(n.Addresses) != len(p.Addresses) {
			return errors.New("TSS manifest identity mismatch")
		}
		for j, a := range n.Addresses {
			if a != p.Addresses[j] {
				return errors.New("TSS manifest address mismatch")
			}
		}
		if len(p.DkgAuthSignature) != 64 {
			return errors.New("missing TSS DKG authentication signature")
		}
		a := dkg.AuthDescriptor{Version: 1, NetworkID: m.NetworkID, NodeID: n.NodeID, PeerID: n.PeerID, IdentityPublic: n.IdentityPublic}
		copy(a.AuthPublic[:], p.DkgAuthPublic)
		copy(a.Signature[:], p.DkgAuthSignature)
		if err := a.Validate(); err != nil {
			return err
		}
		auth = append(auth, a)
	}
	if t.Operation == "DKG" {
		if err := dkg.ValidateAuth(m, auth); err != nil {
			return err
		}
	}
	if t.Operation == "DKG" {
		if m.OldEpoch != 0 || m.NextEpoch != 1 {
			return errors.New("invalid initial TSS epoch")
		}
	} else if m.NextEpoch != t.Next.Epoch {
		return errors.New("invalid maintenance TSS epoch")
	}
	return nil
}
