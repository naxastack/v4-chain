package registrywire

import (
	"bytes"
	"crypto/sha256"
	"github.com/btcsuite/btcd/chaincfg"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"reflect"
	"testing"
)

func TestSnapshotDigestDomainAndTampering(t *testing.T) {
	g := chaincfg.RegressionNetParams.GenesisHash
	m := core.RegistryManifestV2{Format: 2, ChainID: "naxa-test", Network: "regtest", Genesis: g[:], RootBindingDigest: bytes.Repeat([]byte{1}, 32), PolicyVersion: 1, EventDigest: bytes.Repeat([]byte{2}, 32), ControlDigest: bytes.Repeat([]byte{3}, 32)}
	r := RegistrySnapshotRefV2{State: StateFromCore(m, bytes.Repeat([]byte{4}, 32), 1), NaxaHeight: 1, NaxaBlockId: bytes.Repeat([]byte{5}, 32), ScanAnchor: RegistryHeaderV2{Hash: g[:]}, AcceptedTip: RegistryHeaderV2{Hash: g[:]}, DigestAlgorithm: DigestAlgorithmV2}
	body, e := r.Marshal()
	if e != nil {
		t.Fatal(e)
	}
	expected := sha256.Sum256(append(append([]byte("naxa/registry/snapshot/v2"), 0), body...))
	r.SnapshotDigest, e = SnapshotDigest(r)
	if e != nil || !bytes.Equal(expected[:], r.SnapshotDigest) || ValidateSnapshot(r) != nil {
		t.Fatal("digest domain mismatch", e)
	}
	if _, e = InitialState(r); e != nil {
		t.Fatal(e)
	}
	r.NaxaHeight++
	if ValidateSnapshot(r) == nil {
		t.Fatal("height not bound")
	}
}
func TestRevisionTypedRoundTripAndEnumBounds(t *testing.T) {
	at := core.Block{Height: 1, Hash: bytes.Repeat([]byte{1}, 32)}
	registration := &core.Registration{ID: 1, ScanStartBlock: core.Point{Height: 1, Hash: bytes.Repeat([]byte{2}, 32)}, RegisteredAt: at}
	old := &core.LegacyBinding{Owner: []byte("alice"), Record: core.Record{RequestID: 1, Entry: core.Entry{Recipient: "alice", Script: append([]byte{0, 20}, bytes.Repeat([]byte{3}, 20)...), CustodyKeyID: "old", DerivationReference: "path", GenerationReference: "proof", KeyEpoch: 1, RuleVersion: 1}, RequestedAt: at, Registration: registration}}
	binding := &core.DerivedBinding{Format: 2, ChainID: "naxa-test", Network: "regtest", Genesis: bytes.Repeat([]byte{4}, 32), Recipient: bytes.Repeat([]byte{5}, 20), RequestID: 101, AllocationIndex: 0, Path: []uint32{0, 0}, WalletID: bytes.Repeat([]byte{6}, 32), RootID: bytes.Repeat([]byte{7}, 32), RootBindingDigest: bytes.Repeat([]byte{8}, 32), GenerationRule: 1, InitialKeyEpoch: 1, Script: append([]byte{0x51, 32}, bytes.Repeat([]byte{9}, 32)...), RequestedAt: at, Registration: registration}
	for _, v := range []core.PublicRevision{{Kind: core.ControlAdded, ProvenanceKind: 2, Script: old.Record.Entry.Script}, {Kind: core.AddressRegistered, Binding: binding, Script: binding.Script}, {Kind: core.LegacyImported, Legacy: old, Script: old.Record.Entry.Script}} {
		v.Revision = 1
		v.EventDigest = bytes.Repeat([]byte{1}, 32)
		v.ControlDigest = bytes.Repeat([]byte{2}, 32)
		wire := RevisionFromCore(v)
		raw, e := wire.Marshal()
		if e != nil {
			t.Fatal(e)
		}
		var decoded PublicRegistryRevisionV2
		if e = decoded.Unmarshal(raw); e != nil {
			t.Fatal(e)
		}
		back, e := decoded.Core()
		if e != nil || !reflect.DeepEqual(v, back) {
			t.Fatal(v, back, e)
		}
	}
	if _, e := (PublicRegistryRevisionV2{Kind: 1, ProvenanceKind: 256}).Core(); e == nil {
		t.Fatal("provenance truncated to uint8")
	}
	if _, e := (PublicRegistryRevisionV2{Kind: 257}).Core(); e == nil {
		t.Fatal("kind truncated to uint8")
	}
}

func TestRemovedActivationStatusKindRejected(t *testing.T) {
	if _, err := (PublicRegistryRevisionV2{Kind: 3}).Core(); err == nil {
		t.Fatal("removed activation status accepted")
	}
}
