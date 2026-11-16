package keeper

import (
	"bytes"
	"encoding/json"
	"fmt"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/tss/authorization"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

func plannedSigningSDKFixture(t *testing.T) (sdk.Context, Keeper, redemption.Request, redemption.Plan) {
	t.Helper()
	ctx, k, op := spendableFixture(t)
	u, e := k.ResolveSpendableUTXO(ctx, op)
	if e != nil {
		t.Fatal(e)
	}
	r := redemption.Request{ChainID: ctx.ChainID(), Genesis: op.Genesis, Owner: sdk.AccAddress(bytes.Repeat([]byte{7}, 20)).String(), Script: append([]byte{0x51, 32}, bytes.Repeat([]byte{4}, 32)...), GrossSat: 3000, MinReceiveSat: 2000, MaxFeeSat: 1000, Policy: redemption.DefaultPolicy(), PolicyVersion: 1, CreatedHeight: uint64(ctx.BlockHeight()), State: redemption.Locked}
	r.Policy.Enabled = true
	r.ClientID[0] = 51
	r.ID = redemption.RequestID(r)
	w := sdkWriter{sdkReader{ctx.KVStore(k.storeKey)}}
	if _, _, e = redemption.CreateLocked(w, r, func() error { return k.redemptionBank.LockWithdrawal(ctx, r.Owner, r.GrossSat) }); e != nil {
		t.Fatal(e)
	}
	p, e := redemption.BuildUnsignedPlan(r, []redemption.UTXO{u}, 1, uint64(ctx.BlockHeight()))
	if e != nil {
		t.Fatal(e)
	}
	if e = redemption.ReservePlan(w, r.ID, p); e != nil {
		t.Fatal(e)
	}
	return ctx, k, r, p
}
func TestWithdrawalPermitSDKLifecycleAndMaintenanceFence(t *testing.T) {
	ctx, k, r, p := plannedSigningSDKFixture(t)
	server := NewMsgServerImpl(k)
	if _, e := server.AuthorizeWithdrawal(ctx, nil); e == nil {
		t.Fatal("nil authorize")
	}
	wrong := p.ID
	wrong[0] ^= 1
	if _, e := server.AuthorizeWithdrawal(ctx, &types.MsgAuthorizeWithdrawal{Sender: r.Owner, RequestId: r.ID[:], PlanId: wrong[:]}); e == nil {
		t.Fatal("changed plan authorized")
	}
	msg := &types.MsgAuthorizeWithdrawal{Sender: r.Owner, RequestId: r.ID[:], PlanId: p.ID[:]}
	out, e := server.AuthorizeWithdrawal(ctx, msg)
	if e != nil {
		t.Fatal(e)
	}
	var permit redemption.SignPermit
	if json.Unmarshal(out.PermitJson, &permit) != nil {
		t.Fatal("permit")
	}
	if _, e = server.AuthorizeWithdrawal(ctx, msg); e != nil {
		t.Fatal("duplicate permit", e)
	}
	if n, e := redemption.RootUnsigned(sdkReader{ctx.KVStore(k.storeKey)}, permit.RootID); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	viewPlan, err := NewQueryServer(k).WithdrawalPlan(ctx, &types.QueryWithdrawalPlanRequest{RequestId: r.ID[:], Revision: p.Revision})
	if err != nil || viewPlan.Plan.ValidationStatus != redemption.AuthorizedState {
		t.Fatal("authorized query mislabeled", err)
	}
	if e = k.CheckUnsignedRoot(ctx, permit.RootID[:]); e == nil {
		t.Fatal("root maintenance allowed before signatures")
	}
	if _, e = server.CancelWithdrawal(ctx, &types.MsgCancelWithdrawal{Owner: r.Owner, RequestId: r.ID[:]}); e == nil {
		t.Fatal("permit refunded")
	}
	committee, ok, e := k.CurrentTSSCommittee(ctx, p.Inputs[0].WalletID[:])
	if e != nil || !ok {
		t.Fatal(e)
	}
	candidate := committee
	candidate.Version++
	candidate.Epoch++
	candidate.Status = "Candidate"
	if e = k.ProposeTSSConfig(ctx, types.MsgProposeTSSConfig{Authority: k.tssAuthority, ExpectedVersion: committee.Version, Committee: &candidate}); e == nil {
		t.Fatal("unsigned root accepted maintenance candidate")
	}
	// An already granted permit outlives the original planning TTL.
	later := ctx.WithBlockHeight(int64(p.Expiry + 1))
	signers := []uint32{}
	for _, v := range committee.Members {
		if len(signers) < int(committee.RequiredSigners) {
			signers = append(signers, v.Slot)
		}
	}
	attemptMsg := &types.MsgStartWithdrawalSignAttempt{Sender: r.Owner, PermitId: permit.ID[:], Signers: signers}
	if _, e = server.StartWithdrawalSignAttempt(later, attemptMsg); e != nil {
		t.Fatal("original plan TTL incorrectly revoked permit", e)
	}
	if _, _, _, e = k.ValidateAuthorizedExecution(later, r.ID); e != nil {
		t.Fatal("post-permit execution", e)
	}
	view, e := k.SigningView(later, authorization.Query{RequestID: r.ID})
	if e != nil || !view.Executable || view.Attempt.Number != 1 {
		t.Fatal("committed view", e)
	}
	list, e := k.SigningView(later, authorization.Query{Limit: 1})
	if e != nil || len(list.Requests) != 1 || list.Requests[0] != r.ID {
		t.Fatal("pending cursor", e)
	}
	if _, e = server.StartWithdrawalSignAttempt(later, attemptMsg); e == nil {
		t.Fatal("overlapping attempt")
	}
	if e = redemption.ValidateState(sdkReader{ctx.KVStore(k.storeKey)}); e != nil {
		t.Fatal("snapshot audit", e)
	}
	img, e := k.exportRedemption(ctx)
	if e != nil || len(img) == 0 {
		t.Fatal("authorized snapshot", e)
	}
	params, _ := k.ModuleParams(ctx)
	wp := params.EffectiveWithdrawalParams()
	wp.Enabled = false
	wp.Version++
	if _, e = server.ConfigureWithdrawalParams(later, &types.MsgConfigureWithdrawalParams{Authority: k.tssAuthority, Params: wp}); e != nil {
		t.Fatal(e)
	}
	if _, _, _, e = k.ValidateAuthorizedExecution(later, r.ID); e == nil {
		t.Fatal("disabled signing")
	}
	if _, e = server.CancelWithdrawal(later, &types.MsgCancelWithdrawal{Owner: r.Owner, RequestId: r.ID[:]}); e == nil {
		t.Fatal("disabled policy refunded authorized contract")
	}
}

// A stored Active task has already had its certificate verified. Reposting the
// identical certificate is an acknowledgement, not a new root transition.
func TestTSSActiveMaintenanceAcknowledgementSurvivesUnsignedFence(t *testing.T) {
	ctx, k := fixture(t)
	id := bytes.Repeat([]byte{1}, 32)
	root := bytes.Repeat([]byte{2}, 32)
	certificate := []byte{3, 4, 5}
	task := types.TSSCeremony{TaskId: id, Sequence: 1, Operation: "Refresh", Status: "Active", Next: &types.TSSCommittee{RootId: root}, ActivationCertificate: certificate}
	raw, e := task.Marshal()
	if e != nil {
		t.Fatal(e)
	}
	ctx.KVStore(k.storeKey).Set(taskKey(id), raw)
	ctx.KVStore(k.storeKey).Set([]byte(fmt.Sprintf("%sroot-unsigned/%x", redemption.Prefix, root)), []byte("1"))
	msg := types.MsgSubmitTSSActivation{Sender: sdk.AccAddress(bytes.Repeat([]byte{7}, 20)).String(), TaskId: id, Certificate: certificate}
	duplicate, e := k.SubmitTSSActivation(ctx, msg)
	if e != nil || !duplicate {
		t.Fatal("existing activation acknowledgement blocked", duplicate, e)
	}
	msg.Certificate = []byte{6}
	if _, e = k.SubmitTSSActivation(ctx, msg); e == nil {
		t.Fatal("conflicting acknowledgement accepted")
	}
}
