package cli

import (
	"bytes"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	core "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	regwire "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"os"
	"path/filepath"
	"testing"
)

func TestRegistryV2CLIReadsBoundedTypedReference(t *testing.T) {
	g := chaincfg.RegressionNetParams.GenesisHash
	state := core.RegistryManifestV2{Format: 2, ChainID: "naxa-test", Network: "regtest", Genesis: g[:], RootBindingDigest: bytes.Repeat([]byte{1}, 32), PolicyVersion: 1, EventDigest: bytes.Repeat([]byte{2}, 32), ControlDigest: bytes.Repeat([]byte{3}, 32)}
	ref := regwire.RegistrySnapshotRefV2{State: regwire.StateFromCore(state, bytes.Repeat([]byte{4}, 32), 1), NaxaHeight: 1, NaxaBlockId: bytes.Repeat([]byte{5}, 32), ScanAnchor: regwire.RegistryHeaderV2{Hash: g[:]}, AcceptedTip: regwire.RegistryHeaderV2{Hash: g[:]}, DigestAlgorithm: regwire.DigestAlgorithmV2}
	var e error
	ref.SnapshotDigest, e = regwire.SnapshotDigest(ref)
	if e != nil {
		t.Fatal(e)
	}
	c := client.Context{}.WithCodec(codec.NewProtoCodec(codectypes.NewInterfaceRegistry()))
	data, e := c.Codec.MarshalJSON(&types.QueryRegistryManifestV2Response{Snapshot: ref})
	if e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(t.TempDir(), "manifest.json")
	if e = os.WriteFile(file, data, 0600); e != nil {
		t.Fatal(e)
	}
	loaded, e := readRegistryV2Reference(file, c)
	if e != nil || loaded.NaxaHeight != 1 {
		t.Fatal(loaded, e)
	}
	if e = os.WriteFile(file, bytes.Repeat([]byte{' '}, 16385), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = readRegistryV2Reference(file, c); e == nil {
		t.Fatal("oversized manifest accepted")
	}
	for _, name := range []string{"registry-manifest-v2", "registry-revisions-v2"} {
		cmd, _, e := GetQueryCmd().Find([]string{name})
		if e != nil || cmd.Name() != name {
			t.Fatal(name, e)
		}
	}
}
