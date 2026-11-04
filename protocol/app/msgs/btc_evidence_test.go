package msgs_test

import (
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/app/msgs"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

// This file is also runnable by explicit filename, without app_test.go and its
// complete TestApp dependency. It validates the production classification maps.
func TestBTCEvidenceNormalMessageContract(t *testing.T) {
	name := sdk.MsgTypeURL(&types.MsgSubmitTxEvidence{})
	if _, ok := msgs.NormalMsgs[name].(*types.MsgSubmitTxEvidence); !ok {
		t.Fatal("evidence is not a normal SDK message")
	}
	if _, ok := msgs.NormalMsgsDydxCustom[name].(*types.MsgSubmitTxEvidence); !ok {
		t.Fatal("missing custom message")
	}
	if _, ok := msgs.AllTypeMessages[name]; !ok {
		t.Fatal("missing all-message registration")
	}
	for _, set := range []map[string]sdk.Msg{msgs.AppInjectedMsgSamples, msgs.InternalMsgSamplesAll, msgs.UnsupportedMsgSamples} {
		if _, ok := set[name]; ok {
			t.Fatal("evidence is categorized as a restricted/system message")
		}
	}
	if _, ok := msgs.UnregisteredMsgs[name]; ok {
		t.Fatal("evidence is unregistered")
	}
	response := sdk.MsgTypeURL(&types.MsgSubmitTxEvidenceResponse{})
	if value, ok := msgs.NormalMsgs[response]; !ok || value != nil {
		t.Fatal("response may be submitted")
	}
	if _, ok := msgs.AllTypeMessages[response]; !ok {
		t.Fatal("missing response registration")
	}
}
