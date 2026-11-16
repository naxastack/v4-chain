package keeper

import (
	"bytes"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

func TestTSSActivationRejectsUnknownTaskWithoutState(t *testing.T) {
	ctx, k := fixture(t)
	m := types.MsgSubmitTSSActivation{Sender: sdk.AccAddress(bytes.Repeat([]byte{1}, 20)).String(), TaskId: bytes.Repeat([]byte{1}, 32), Certificate: []byte{1}}
	if _, e := k.SubmitTSSActivation(ctx, m); e == nil {
		t.Fatal("unknown task activated")
	}
	if _, found, e := k.TSSTask(ctx, m.TaskId); e != nil || found {
		t.Fatal(found, e)
	}
}
