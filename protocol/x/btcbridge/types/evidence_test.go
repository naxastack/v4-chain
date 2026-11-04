package types

import (
	"bytes"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/app/module"
	"testing"
)

func TestEvidenceProtoSignersAndDefaultSafety(t *testing.T) {
	r, e := module.NewInterfaceRegistry(sdk.GetConfig().GetBech32AccountAddrPrefix(), sdk.GetConfig().GetBech32ValidatorAddrPrefix())
	if e != nil {
		t.Fatal(e)
	}
	RegisterInterfaces(r)
	cdc := codec.NewProtoCodec(r)
	sender := sdk.AccAddress(bytes.Repeat([]byte{8}, 20))
	genesis := chaincfg.RegressionNetParams.GenesisHash
	m := &MsgSubmitTxEvidence{Sender: sender.String(), Network: "regtest", RuleVersion: 1, BitcoinGenesis: genesis[:], BlockHash: make([]byte, 32), RawTx: make([]byte, 10)}
	if e = m.ValidateBasic(); e != nil {
		t.Fatal(e)
	}
	b, e := proto.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	var decoded MsgSubmitTxEvidence
	if e = proto.Unmarshal(b, &decoded); e != nil || !proto.Equal(m, &decoded) {
		t.Fatal(e)
	}
	signers, _, e := cdc.GetMsgV1Signers(m)
	if e != nil || len(signers) != 1 || !bytes.Equal(signers[0], sender) {
		t.Fatal(e)
	}
	if DefaultParams().EffectiveEvidenceParams().Enabled {
		t.Fatal("evidence enabled by default")
	}
	legacy := DefaultParams()
	legacy.Evidence = nil
	if e = legacy.Validate(); e != nil || legacy.EffectiveEvidenceParams().Enabled {
		t.Fatal("legacy params became unsafe", e)
	}
	for _, kind := range []string{"raw", "siblings", "index", "sender", "genesis"} {
		t.Run(kind, func(t *testing.T) {
			bad := *m
			switch kind {
			case "raw":
				bad.RawTx = make([]byte, 100*1024+1)
			case "siblings":
				bad.MerkleSiblings = make([][]byte, 33)
			case "index":
				bad.TxIndex = 1
			case "sender":
				bad.Sender = "invalid"
			case "genesis":
				bad.BitcoinGenesis = []byte{1}
			}
			if bad.ValidateBasic() == nil {
				t.Fatal("bad shape accepted")
			}
		})
	}
}
