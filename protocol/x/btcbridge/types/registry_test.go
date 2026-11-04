package types

import (
	"bytes"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/app/module"
	"os"
	"testing"
)

func TestRegistryD10FixtureAndMessageSigners(t *testing.T) {
	// Standalone SDK tests default to cosmos; the frozen naxa CLI uses dydx.
	config := sdk.GetConfig()
	prefix, pub := config.GetBech32AccountAddrPrefix(), config.GetBech32AccountPubPrefix()
	config.SetBech32PrefixForAccount("dydx", "dydxpub")
	t.Cleanup(func() { config.SetBech32PrefixForAccount(prefix, pub) })
	r, e := module.NewInterfaceRegistry(sdk.GetConfig().GetBech32AccountAddrPrefix(), sdk.GetConfig().GetBech32ValidatorAddrPrefix())
	if e != nil {
		t.Fatal(e)
	}
	RegisterInterfaces(r)
	cdc := codec.NewProtoCodec(r)
	b, e := os.ReadFile("testdata/registry-regtest.json")
	if e != nil {
		t.Fatal(e)
	}
	var g RegistryGenesis
	if e = cdc.UnmarshalJSON(b, &g); e != nil {
		t.Fatal(e)
	}
	if _, e = g.Config.Core(g.Config.NaxaChainId); e != nil {
		t.Fatal("D10 manifest invalid", e)
	}
	for _, m := range []sdk.Msg{&MsgRequestDepositAddress{Sender: g.Config.Generators[0], Network: "regtest", RuleVersion: 1}, &MsgFinalizeDepositAddress{Sender: g.Config.Generators[0], Network: "regtest", RuleVersion: 1, RequestId: 1, Evidence: g.Config.Entries[0]}} {
		b, e := proto.Marshal(m)
		if e != nil {
			t.Fatal(e)
		}
		copy := proto.Clone(m)
		copy.Reset()
		if e = proto.Unmarshal(b, copy); e != nil || !proto.Equal(m, copy) {
			t.Fatal("Proto mismatch", e)
		}
		s, _, e := cdc.GetMsgV1Signers(m)
		addr, e2 := sdk.AccAddressFromBech32(g.Config.Generators[0])
		if e != nil || e2 != nil || len(s) != 1 || !bytes.Equal(s[0], addr) {
			t.Fatal("wrong signer", e, e2)
		}
	}
	bad := g.Config
	bad.Entries = append([]ApprovedAddress(nil), g.Config.Entries...)
	bad.Entries[1].Script = bad.Entries[0].Script
	if _, e = bad.Core(g.Config.NaxaChainId); e == nil {
		t.Fatal("duplicate script accepted")
	}
	if _, e = g.Config.Core("other-chain"); e == nil {
		t.Fatal("wrong SDK chain accepted")
	}
}
