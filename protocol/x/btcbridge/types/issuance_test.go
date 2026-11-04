package types

import (
	"bytes"
	"testing"

	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/app/module"
)

func TestCreditParamsAndProtoSigners(t *testing.T) {
	asset, policy, metadata := IsolatedTestBTCAsset()
	if asset.Id != 2 || asset.DenomExponent != -8 || asset.AtomicResolution != -8 || policy.PerpetualEnabled || !policy.WithdrawalsEnabled || metadata.Validate() != nil {
		t.Fatal("invalid test asset configuration")
	}
	p := DefaultParams()
	if p.EffectiveIssuanceParams().Enabled || p.Validate() != nil {
		t.Fatal("unsafe defaults")
	}
	p.Issuance = DefaultIssuanceParams()
	p.Issuance.Enabled = true
	if p.Validate() == nil {
		t.Fatal("enabled without headers/evidence")
	}
	p.Enabled = true
	p.Evidence = DefaultEvidenceParams()
	p.Evidence.Enabled = true
	if e := p.Validate(); e != nil {
		t.Fatal(e)
	}
	p.Issuance.AssetId = 0
	if p.Validate() == nil {
		t.Fatal("USDC binding accepted")
	}
	reg, e := module.NewInterfaceRegistry(sdk.GetConfig().GetBech32AccountAddrPrefix(), sdk.GetConfig().GetBech32ValidatorAddrPrefix())
	if e != nil {
		t.Fatal(e)
	}
	RegisterInterfaces(reg)
	cdc := codec.NewProtoCodec(reg)
	gen := EvidenceConfig().Genesis
	sender := sdk.AccAddress(bytes.Repeat([]byte{13}, 20))
	m := &MsgCreditDeposit{Sender: sender.String(), TxRef: &TxEvidenceRef{BitcoinGenesis: gen[:], BlockHash: make([]byte, 32), Txid: make([]byte, 32)}, RuleVersion: 1}
	if e = m.ValidateBasic(); e != nil {
		t.Fatal(e)
	}
	signers, _, e := cdc.GetMsgV1Signers(m)
	if e != nil || len(signers) != 1 || !bytes.Equal(signers[0], sender) {
		t.Fatal(signers, e)
	}
	raw, e := proto.Marshal(m)
	if e != nil {
		t.Fatal(e)
	}
	var restored MsgCreditDeposit
	if e = proto.Unmarshal(raw, &restored); e != nil || !proto.Equal(m, &restored) {
		t.Fatal(e)
	}
	if e = ValidateCreditMessageOrder([]sdk.Msg{m, &MsgSubmitTxEvidence{}}); e == nil {
		t.Fatal("proof after credit accepted")
	}
	if e = ValidateCreditMessageOrder([]sdk.Msg{&MsgSubmitTxEvidence{}, m}); e != nil {
		t.Fatal(e)
	}
}
