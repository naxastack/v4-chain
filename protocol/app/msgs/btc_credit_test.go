package msgs_test

import (
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/app/msgs"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

func TestBTCCreditNormalMessageContract(t *testing.T) {
	name := sdk.MsgTypeURL(&types.MsgCreditDeposit{})
	if _, ok := msgs.NormalMsgs[name].(*types.MsgCreditDeposit); !ok {
		t.Fatal("credit not normal")
	}
	if _, ok := msgs.NormalMsgsDydxCustom[name].(*types.MsgCreditDeposit); !ok {
		t.Fatal("credit not custom")
	}
	if _, ok := msgs.AllTypeMessages[name]; !ok {
		t.Fatal("credit not registered")
	}
	response := sdk.MsgTypeURL(&types.MsgCreditDepositResponse{})
	if v, ok := msgs.NormalMsgs[response]; !ok || v != nil {
		t.Fatal("response submit allowed")
	}
	for _, set := range []map[string]sdk.Msg{msgs.AppInjectedMsgSamples, msgs.InternalMsgSamplesAll, msgs.UnsupportedMsgSamples} {
		if _, ok := set[name]; ok {
			t.Fatal("wrong category")
		}
	}
}
