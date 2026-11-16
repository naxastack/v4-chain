package registrywire

import (
	"bytes"
	"crypto/sha256"
	"github.com/btcsuite/btcd/chaincfg"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"math"
)

const DigestAlgorithmV2 = "sha256-registry-v2"

func StateFromCore(m core.RegistryManifestV2, wallet []byte, generationRule uint32) RegistryStateManifestV2 {
	return RegistryStateManifestV2{WalletId: wallet, GenerationRule: generationRule, Format: m.Format, NaxaChainId: m.ChainID, Network: m.Network, BitcoinGenesis: m.Genesis, RootBindingDigest: m.RootBindingDigest, PolicyVersion: m.PolicyVersion, Revision: m.Revision, ControlCount: m.ControlCount, RegistrationCount: m.RegistrationCount, EventDigest: m.EventDigest, ControlDigest: m.ControlDigest, SafetyStateVersion: m.SafetyStateVersion, Paused: m.Paused, LegacyIdReserve: m.LegacyIDReserve, LegacyEntries: m.LegacyEntries, LegacyControls: m.LegacyControls, LegacyRegistrations: m.LegacyRegistrations, LegacyDigest: m.LegacyDigest}
}
func (m RegistryStateManifestV2) Core() core.RegistryManifestV2 {
	return core.RegistryManifestV2{Format: m.Format, ChainID: m.NaxaChainId, Network: m.Network, Genesis: m.BitcoinGenesis, RootBindingDigest: m.RootBindingDigest, PolicyVersion: m.PolicyVersion, Revision: m.Revision, ControlCount: m.ControlCount, RegistrationCount: m.RegistrationCount, EventDigest: m.EventDigest, ControlDigest: m.ControlDigest, SafetyStateVersion: m.SafetyStateVersion, Paused: m.Paused, LegacyIDReserve: m.LegacyIdReserve, LegacyEntries: m.LegacyEntries, LegacyControls: m.LegacyControls, LegacyRegistrations: m.LegacyRegistrations, LegacyDigest: m.LegacyDigest}
}
func SnapshotDigest(ref RegistrySnapshotRefV2) ([]byte, error) {
	ref.SnapshotDigest = nil
	data, e := ref.Marshal()
	if e != nil {
		return nil, e
	}
	h := sha256.Sum256(append([]byte("naxa/registry/snapshot/v2\x00"), data...))
	return h[:], nil
}

// ValidateSnapshot checks framing/integrity, not remote-node authenticity or BTC
// finality. A synchronized local committed-state source is still required.
func ValidateSnapshot(ref RegistrySnapshotRefV2) error {
	m := ref.State
	g := chaincfg.RegressionNetParams.GenesisHash
	if m.Format != 2 || len(m.WalletId) != 32 || bytes.Equal(m.WalletId, make([]byte, 32)) || m.GenerationRule != 1 || m.NaxaChainId == "" || len(m.NaxaChainId) > 128 || m.Network != "regtest" || !bytes.Equal(m.BitcoinGenesis, g[:]) || m.PolicyVersion == 0 || ref.NaxaHeight == 0 || ref.NaxaHeight > math.MaxInt64 || len(ref.NaxaBlockId) != 32 || bytes.Equal(ref.NaxaBlockId, make([]byte, 32)) || ref.DigestAlgorithm != DigestAlgorithmV2 || len(m.RootBindingDigest) != 32 || len(m.EventDigest) != 32 || len(m.ControlDigest) != 32 || m.Revision > core.MaxPublicRevisions || m.ControlCount > uint64(core.MaxDerivedAllocations)+core.MaxLegacyControlScripts || m.RegistrationCount > uint64(core.MaxDerivedAllocations) || m.RegistrationCount > m.ControlCount || ref.ScanAnchor.Height != 0 || !bytes.Equal(ref.ScanAnchor.Hash, g[:]) || ref.ScanAnchor.Revision != 0 || ref.ScanAnchor.LastProgress != 0 || len(ref.AcceptedTip.Hash) != 32 || bytes.Equal(ref.AcceptedTip.Hash, make([]byte, 32)) || m.LegacyIdReserve > 100 || m.LegacyEntries > m.LegacyIdReserve || m.LegacyControls > 128 || m.LegacyRegistrations > m.LegacyEntries || m.LegacyRegistrations > m.RegistrationCount {
		return core.ErrEvidence
	}
	if m.LegacyIdReserve == 0 {
		if m.LegacyEntries != 0 || m.LegacyControls != 0 || m.LegacyRegistrations != 0 || len(m.LegacyDigest) != 0 {
			return core.ErrEvidence
		}
	} else if len(m.LegacyDigest) != 32 {
		return core.ErrEvidence
	}
	digest, e := SnapshotDigest(ref)
	if e != nil {
		return e
	}
	if !bytes.Equal(digest, ref.SnapshotDigest) {
		return core.ErrEvidence
	}
	return nil
}
func blockFromCore(v core.Block) RegistryBlockV2 {
	return RegistryBlockV2{Height: v.Height, Hash: v.Hash}
}
func (v RegistryBlockV2) core() core.Block { return core.Block{Height: v.Height, Hash: v.Hash} }
func registrationFromCore(v *core.Registration) *RegistryRegistrationV2 {
	if v == nil {
		return nil
	}
	return &RegistryRegistrationV2{Id: v.ID, ScanStartBlock: RegistryHeaderV2{Hash: v.ScanStartBlock.Hash, Height: v.ScanStartBlock.Height}, RegisteredAt: blockFromCore(v.RegisteredAt)}
}
func (v *RegistryRegistrationV2) core() (*core.Registration, error) {
	if v == nil {
		return nil, nil
	}
	if v.ScanStartBlock.LastProgress != 0 || v.ScanStartBlock.Revision != 0 {
		return nil, core.ErrEvidence
	}
	return &core.Registration{ID: v.Id, ScanStartBlock: core.Point{Height: v.ScanStartBlock.Height, Hash: v.ScanStartBlock.Hash}, RegisteredAt: v.RegisteredAt.core()}, nil
}
func RevisionFromCore(v core.PublicRevision) PublicRegistryRevisionV2 {
	out := PublicRegistryRevisionV2{Revision: v.Revision, Kind: uint32(v.Kind), Script: v.Script, ControlId: v.ControlID, ProvenanceKind: uint32(v.ProvenanceKind), RootBindingDigest: v.RootBindingDigest, EventDigest: v.EventDigest, ControlDigest: v.ControlDigest, ControlCount: v.ControlCount, RegistrationCount: v.RegistrationCount}
	if b := v.Binding; b != nil {
		out.Binding = &RegistryDerivedBindingV2{Format: b.Format, NaxaChainId: b.ChainID, Network: b.Network, BitcoinGenesis: b.Genesis, Recipient: b.Recipient, RequestId: b.RequestID, AllocationIndex: b.AllocationIndex, Path: b.Path, WalletId: b.WalletID, RootId: b.RootID, RootBindingDigest: b.RootBindingDigest, GenerationRule: b.GenerationRule, InitialKeyEpoch: b.InitialKeyEpoch, Script: b.Script, RequestedAt: blockFromCore(b.RequestedAt), Registration: registrationFromCore(b.Registration)}
	}
	if b := v.Legacy; b != nil {
		e := b.Record.Entry
		out.Legacy = &RegistryLegacyBindingV2{Owner: b.Owner, RequestId: b.Record.RequestID, Entry: LegacyApprovedAddressV2{Recipient: e.Recipient, Script: e.Script, CustodyKeyId: e.CustodyKeyID, DerivationReference: e.DerivationReference, GenerationReference: e.GenerationReference, KeyEpoch: e.KeyEpoch, RuleVersion: e.RuleVersion}, RequestedAt: blockFromCore(b.Record.RequestedAt), Registration: registrationFromCore(b.Record.Registration)}
	}
	return out
}
func (v PublicRegistryRevisionV2) Core() (core.PublicRevision, error) {
	if v.Kind < 1 || v.Kind > 4 || v.Kind == 3 || v.ProvenanceKind > 255 {
		return core.PublicRevision{}, core.ErrEvidence
	}
	out := core.PublicRevision{Revision: v.Revision, Kind: core.RevisionKind(v.Kind), Script: v.Script, ControlID: v.ControlId, ProvenanceKind: uint8(v.ProvenanceKind), RootBindingDigest: v.RootBindingDigest, EventDigest: v.EventDigest, ControlDigest: v.ControlDigest, ControlCount: v.ControlCount, RegistrationCount: v.RegistrationCount}
	if b := v.Binding; b != nil {
		r, e := b.Registration.core()
		if e != nil {
			return out, e
		}
		out.Binding = &core.DerivedBinding{Format: b.Format, ChainID: b.NaxaChainId, Network: b.Network, Genesis: b.BitcoinGenesis, Recipient: b.Recipient, RequestID: b.RequestId, AllocationIndex: b.AllocationIndex, Path: b.Path, WalletID: b.WalletId, RootID: b.RootId, RootBindingDigest: b.RootBindingDigest, GenerationRule: b.GenerationRule, InitialKeyEpoch: b.InitialKeyEpoch, Script: b.Script, RequestedAt: b.RequestedAt.core(), Registration: r}
	}
	if b := v.Legacy; b != nil {
		r, e := b.Registration.core()
		if e != nil {
			return out, e
		}
		e0 := b.Entry
		out.Legacy = &core.LegacyBinding{Owner: b.Owner, Record: core.Record{RequestID: b.RequestId, Entry: core.Entry{Recipient: e0.Recipient, Script: e0.Script, CustodyKeyID: e0.CustodyKeyId, DerivationReference: e0.DerivationReference, GenerationReference: e0.GenerationReference, KeyEpoch: e0.KeyEpoch, RuleVersion: e0.RuleVersion}, RequestedAt: b.RequestedAt.core(), Registration: r}}
	}
	return out, nil
}

// InitialState supplies H0 from the same fixed reference as all pages, avoiding
// an unpinned second policy query during a full rebuild.
func InitialState(ref RegistrySnapshotRefV2) (core.RegistryManifestV2, error) {
	if e := ValidateSnapshot(ref); e != nil {
		return core.RegistryManifestV2{}, e
	}
	return core.InitialPublicManifest(ref.State.Core(), ref.State.WalletId, ref.State.GenerationRule)
}
