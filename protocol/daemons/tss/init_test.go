package tss

import (
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/keeper"
	"path/filepath"
	"testing"
)

func TestNodeInitializationProducesAuthenticatedPublicDescriptor(t *testing.T) {
	home := filepath.Join(t.TempDir(), "node")
	wallet := make([]byte, 32)
	wallet[0] = 1
	m, e := InitNode(home, "naxa-init", wallet, "A", 1, "/ip4/127.0.0.1/tcp/14501")
	if e != nil {
		t.Fatal(e)
	}
	a := dkg.AuthDescriptor{Version: 1, NetworkID: keeper.TSSNetworkID("naxa-init", chaincfg.RegressionNetParams.GenesisHash[:], wallet), NodeID: m.NodeId, PeerID: m.PeerId}
	copy(a.IdentityPublic[:], m.IdentityPublic)
	copy(a.AuthPublic[:], m.DkgAuthPublic)
	copy(a.Signature[:], m.DkgAuthSignature)
	if e = a.Validate(); e != nil {
		t.Fatal(e)
	}
	if _, e = InitNode(home, "naxa-init", wallet, "A", 1, "/ip4/127.0.0.1/tcp/14501"); e == nil {
		t.Fatal("existing identity overwritten")
	}
}
