package keeper

import (
	"bytes"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

func TestTSSAuthorizationRejectsMissingVerifierAndUnknownTask(t *testing.T) {
	ctx, k := fixture(t)
	k = k.WithTSSAuthority(sdk.AccAddress(bytes.Repeat([]byte{1}, 20)).String())
	if k.AuthorizeTSSCeremony(ctx, types.MsgAuthorizeTSSCeremony{}) == nil {
		t.Fatal("missing verifier accepted")
	}
	if _, ok, e := k.TSSTask(ctx, bytes.Repeat([]byte{1}, 32)); e != nil || ok {
		t.Fatal(ok, e)
	}
	if _, _, e := k.TSSTask(ctx, []byte{1}); e == nil {
		t.Fatal("invalid id accepted")
	}
}
