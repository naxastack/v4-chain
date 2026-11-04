package bitcoin

import (
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/x/authz"
	btc "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func TestCreditInspectionAndOrder(t *testing.T) {
	credit := &btc.MsgCreditDeposit{}
	msgs, err := Inspect([]sdk.Msg{&btc.MsgSubmitTxEvidence{}, credit})
	if err != nil || len(msgs) != 2 {
		t.Fatal(msgs, err)
	}
	if _, err = Inspect([]sdk.Msg{credit, &btc.MsgSubmitTxEvidence{}}); err == nil {
		t.Fatal("proof after credit accepted")
	}
	wrapper := authz.NewMsgExec(sdk.AccAddress(make([]byte, 20)), []sdk.Msg{credit})
	if _, err = Inspect([]sdk.Msg{&wrapper}); err == nil {
		t.Fatal("wrapped credit accepted")
	}
}
func TestInspectDoesNotAddSpendConflictVeto(t *testing.T) {
	// The envelope inspector must not infer a cross-SDK spend veto from raw proof
	// contents. Existing deterministic proof/position checks belong to D13.
	proof := &btc.MsgSubmitTxEvidence{RawTx: []byte("not parsed by envelope inspection")}
	msgs, err := Inspect([]sdk.Msg{proof, &btc.MsgCreditDeposit{}})
	if err != nil || len(msgs) != 2 {
		t.Fatal(msgs, err)
	}
}
