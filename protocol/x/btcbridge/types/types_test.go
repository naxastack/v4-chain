package types

import (
	"bytes"
	"testing"

	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/app/module"
)

func TestProtoCodecSignerAndDefaultSafety(t *testing.T) {
	registry, e := module.NewInterfaceRegistry(sdk.GetConfig().GetBech32AccountAddrPrefix(), sdk.GetConfig().GetBech32ValidatorAddrPrefix())
	if e != nil {
		t.Fatal(e)
	}
	RegisterInterfaces(registry)
	cdc := codec.NewProtoCodec(registry)
	sender := sdk.AccAddress(bytes.Repeat([]byte{8}, 20))
	m := &MsgSubmitHeaders{Sender: sender.String(), Network: "regtest", RuleVersion: 1, Headers: [][]byte{make([]byte, 80)}}
	b, e := proto.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	var decoded MsgSubmitHeaders
	if e = proto.Unmarshal(b, &decoded); e != nil || !proto.Equal(m, &decoded) {
		t.Fatal("Proto round trip", e)
	}
	signers, _, e := cdc.GetMsgV1Signers(m)
	if e != nil || len(signers) != 1 || !bytes.Equal(signers[0], sender) {
		t.Fatal("signed sender annotation", e)
	}
	g := DefaultGenesis()
	if g.Params.Enabled || g.Params.Network != "regtest" || g.Validate() != nil {
		t.Fatal("unsafe default genesis")
	}
	t.Logf("default_genesis=%s", cdc.MustMarshalJSON(g))
	g.Params.Network = "mainnet"
	if g.Validate() == nil {
		t.Fatal("unapproved mainnet enabled")
	}
	g = DefaultGenesis()
	g.Params.RuleVersion++
	if g.Validate() == nil {
		t.Fatal("unknown rule accepted")
	}
}
