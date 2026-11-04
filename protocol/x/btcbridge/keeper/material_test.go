package keeper

import (
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

func TestAdmissionMaterialReadOnlyAndBounds(t *testing.T) {
	ctx, k, msg := evidenceFixture(t)
	before, err := k.ExportModuleGenesis(ctx)
	if err != nil {
		t.Fatal(err)
	}
	view, needs, err := k.ResolveAdmissionMaterial(ctx, []sdk.Msg{msg})
	if err != nil || len(needs) != 1 || view.TipHeight != 2 {
		t.Fatalf("%v %v %v", view, needs, err)
	}
	after, err := k.ExportModuleGenesis(ctx)
	if err != nil || string(before.Evidence.Snapshot) != string(after.Evidence.Snapshot) {
		t.Fatal("material check mutated state")
	}
	msgs := make([]sdk.Msg, 33)
	for i := range msgs {
		msgs[i] = msg
	}
	if _, _, err = k.ResolveAdmissionMaterial(ctx, msgs); err == nil {
		t.Fatal("proof budget")
	}
	if _, _, err = k.ResolveAdmissionMaterial(ctx, []sdk.Msg{&types.MsgSubmitHeaders{}, msg}); err == nil {
		t.Fatal("mixed headers and proof")
	}
	bad := *msg
	bad.RawTx = append([]byte(nil), msg.RawTx...)
	bad.RawTx[len(bad.RawTx)-1] ^= 1
	if _, _, err = k.ResolveAdmissionMaterial(ctx, []sdk.Msg{&bad}); err == nil {
		t.Fatal("invalid proof")
	}
}

func TestCommittedAdmissionOnlyGatesSameHeightEvidence(t *testing.T) {
	ctx, k, msg := evidenceFixture(t)
	many := make([]sdk.Msg, 33)
	for i := range many {
		many[i] = msg
	}
	if k.MarkCommittedAdmission(ctx, many) == nil {
		t.Fatal("invalid proposal budget accepted")
	}
	if _, err := NewMsgServerImpl(k).SubmitTxEvidence(ctx, msg); err == nil {
		t.Fatal("invalid block material executed")
	}
	if _, err := NewMsgServerImpl(k).SubmitTxEvidence(ctx.WithBlockHeight(ctx.BlockHeight()+1), msg); err != nil {
		t.Fatal("previous block failure poisoned next block", err)
	}
}
