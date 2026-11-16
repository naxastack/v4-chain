package registry

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"github.com/btcsuite/btcd/chaincfg"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	rw "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
)

// SnapshotRefV2 separates the query locator/head from immutable registry content.
// A matching digest is not an RPC authenticity proof. Only a validated complete
// installation may construct the production reader for this reference.
type SnapshotRefV2 struct {
	// WorkStart is derived from authenticated registration events, not a wire claim.
	WorkStart   *Point
	Manifest    core.RegistryManifestV2
	Height      uint64
	BlockID     []byte
	Anchor, Tip Point
}

func (r SnapshotRefV2) ContentViewID() ([32]byte, error) {
	m := r.Manifest
	g := chaincfg.RegressionNetParams.GenesisHash
	if m.Format != 2 || m.ChainID == "" || len(m.ChainID) > 128 || m.Network != "regtest" || !bytes.Equal(m.Genesis, g[:]) || m.PolicyVersion == 0 || len(m.RootBindingDigest) != 32 || len(m.EventDigest) != 32 || len(m.ControlDigest) != 32 || r.Height == 0 || len(r.BlockID) != 32 || r.Anchor.Height != 0 || !bytes.Equal(r.Anchor.Hash, g[:]) || m.ControlCount > uint64(core.MaxDerivedAllocations)+core.MaxLegacyControlScripts || m.RegistrationCount > uint64(core.MaxDerivedAllocations) || m.Revision > core.MaxPublicRevisions {
		return [32]byte{}, ErrSnapshot
	}
	// Struct encoding has a fixed field order and no maps. This is a local cache
	// identity, separate from the public canonical event/control digest codecs.
	payload, e := json.Marshal(struct {
		Manifest core.RegistryManifestV2
		Anchor   Point
	}{m, r.Anchor})
	if e != nil {
		return [32]byte{}, e
	}
	b := []byte("naxa/registry/content-view/v2")
	b = binary.BigEndian.AppendUint32(b, uint32(len(payload)))
	b = append(b, payload...)
	return sha256.Sum256(b), nil
}
func cloneRefV2(r SnapshotRefV2) SnapshotRefV2 {
	if r.WorkStart != nil {
		p := *r.WorkStart
		p.Hash = bytes.Clone(p.Hash)
		r.WorkStart = &p
	}
	m := &r.Manifest
	m.Genesis = bytes.Clone(m.Genesis)
	m.RootBindingDigest = bytes.Clone(m.RootBindingDigest)
	m.EventDigest = bytes.Clone(m.EventDigest)
	m.ControlDigest = bytes.Clone(m.ControlDigest)
	m.LegacyDigest = bytes.Clone(m.LegacyDigest)
	r.BlockID = bytes.Clone(r.BlockID)
	r.Anchor.Hash = bytes.Clone(r.Anchor.Hash)
	r.Tip.Hash = bytes.Clone(r.Tip.Hash)
	return r
}

// RegistryScriptReader is the script-query port shared by fixed DB readers
// and bounded caches. Installation and durable job cursors remain separate.
type RegistryScriptReader interface {
	Ref() SnapshotRefV2
	Lookup(context.Context, []byte) (Address, bool, error)
	Controlled(context.Context, []byte) (bool, error)
	Close() error
}

// RefFromWire validates framing/integrity and returns an owned local reference.
// Endpoint authenticity and current finality remain the host's responsibility.
func RefFromWire(ref rw.RegistrySnapshotRefV2) (SnapshotRefV2, error) {
	if e := rw.ValidateSnapshot(ref); e != nil {
		return SnapshotRefV2{}, e
	}
	return cloneRefV2(localRef(ref)), nil
}
