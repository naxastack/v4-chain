package keeper

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

type escrowStub struct {
	k    Keeper
	fail bool
}

func (b escrowStub) WithdrawalEscrowSat(ctx sdk.Context) (uint64, error) {
	var n uint64
	raw := ctx.KVStore(b.k.storeKey).Get([]byte("test/escrow"))
	if raw != nil && json.Unmarshal(raw, &n) != nil {
		return 0, errors.New("bad escrow")
	}
	return n, nil
}
func (b escrowStub) LockWithdrawal(ctx sdk.Context, owner string, n uint64) error {
	v, _ := b.WithdrawalEscrowSat(ctx)
	raw, _ := json.Marshal(v + n)
	ctx.KVStore(b.k.storeKey).Set([]byte("test/escrow"), raw)
	if b.fail {
		return errors.New("injected bank failure")
	}
	return nil
}
func (b escrowStub) RefundWithdrawal(ctx sdk.Context, owner string, n uint64) error {
	v, _ := b.WithdrawalEscrowSat(ctx)
	if v < n {
		return redemption.ErrState
	}
	raw, _ := json.Marshal(v - n)
	ctx.KVStore(b.k.storeKey).Set([]byte("test/escrow"), raw)
	if b.fail {
		return errors.New("injected refund failure")
	}
	return nil
}
func (b escrowStub) BurnLockedWithdrawal(ctx sdk.Context, n uint64) error {
	return b.RefundWithdrawal(ctx, "", n)
}
func withdrawalFixture(t *testing.T) (sdk.Context, Keeper, *types.MsgRequestWithdrawal) {
	ctx, k, m := derivedAddressFixture(t)
	if _, e := k.ConfigureTSSAddressPolicy(ctx, m); e != nil {
		t.Fatal(e)
	}
	h := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	if _, e := k.SubmitHeaders(ctx, [][]byte{raw(h)}); e != nil {
		t.Fatal(e)
	}
	params, e := k.ModuleParams(ctx)
	if e != nil {
		t.Fatal(e)
	}
	params.Evidence.Enabled = true
	params.Issuance = types.DefaultIssuanceParams()
	params.Issuance.Enabled = true
	b, _ := json.Marshal(params)
	ctx.KVStore(k.storeKey).Set(moduleParamsKey, b)
	k = k.WithIssuance(assetStub{}, bankStub{k: k}).WithRedemption(escrowStub{k: k})
	wp := types.DefaultWithdrawalParams()
	wp.Enabled = true
	wp.Version = 1
	if _, e := NewMsgServerImpl(k).ConfigureWithdrawalParams(ctx, &types.MsgConfigureWithdrawalParams{Authority: m.Authority, Params: wp}); e != nil {
		t.Fatal(e)
	}
	a, e := btcutil.NewAddressTaproot(bytes.Repeat([]byte{9}, 32), &chaincfg.RegressionNetParams)
	if e != nil {
		t.Fatal(e)
	}
	owner := sdk.AccAddress(bytes.Repeat([]byte{7}, 20)).String()
	return ctx, k, &types.MsgRequestWithdrawal{Owner: owner, ClientId: bytes.Repeat([]byte{8}, 16), Destination: a.EncodeAddress(), GrossSat: 10000, MinReceiveSat: 8000, MaxFeeSat: 1000}
}
func TestWithdrawalSDKAtomicRetryCancelAndRestore(t *testing.T) {
	ctx, k, msg := withdrawalFixture(t)
	server := NewMsgServerImpl(k)
	result, e := server.RequestWithdrawal(ctx, msg)
	if e != nil {
		t.Fatal(e)
	}
	again, e := server.RequestWithdrawal(ctx.WithBlockHeight(2), msg)
	if e != nil || !again.AlreadyRequested {
		t.Fatal(again, e)
	}
	bad := *msg
	bad.GrossSat++
	if _, e = server.RequestWithdrawal(ctx, &bad); e == nil {
		t.Fatal("conflicting retry")
	}
	id, _ := types.WithdrawalID(result.Request.RequestId)
	img, e := k.exportRedemption(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if len(img) == 0 {
		t.Fatal("missing snapshot")
	}
	if e = redemption.ValidateState(sdkReader{ctx.KVStore(k.storeKey)}); e != nil {
		t.Fatal(e)
	}
	q, e := NewQueryServer(k).Withdrawals(ctx, &types.QueryWithdrawalsRequest{Owner: msg.Owner, Limit: 1})
	if e != nil || len(q.Requests) != 1 {
		t.Fatal(q, e)
	}
	failed := k.WithRedemption(escrowStub{k: k, fail: true})
	if _, e = NewMsgServerImpl(failed).CancelWithdrawal(ctx, &types.MsgCancelWithdrawal{Owner: msg.Owner, RequestId: id[:]}); e == nil {
		t.Fatal("refund error ignored")
	}
	got, _, _ := redemption.GetRequest(sdkReader{ctx.KVStore(k.storeKey)}, id)
	if got.State != redemption.Locked {
		t.Fatal("partial cancellation")
	}
	v, _ := k.redemptionBank.WithdrawalEscrowSat(ctx)
	if v != 10000 {
		t.Fatal("partial bank refund", v)
	}
	if _, e = server.CancelWithdrawal(ctx, &types.MsgCancelWithdrawal{Owner: msg.Owner, RequestId: id[:]}); e != nil {
		t.Fatal(e)
	}
	if _, e = server.CancelWithdrawal(ctx, &types.MsgCancelWithdrawal{Owner: msg.Owner, RequestId: id[:]}); e != nil {
		t.Fatal("cancel retry", e)
	}
	v, _ = k.redemptionBank.WithdrawalEscrowSat(ctx)
	if v != 0 {
		t.Fatal("double refund")
	}
	// Restore exact public request state into an otherwise separate SDK store.
	fresh, fk, _ := withdrawalFixture(t)
	_ = fk.redemptionBank.LockWithdrawal(fresh, msg.Owner, 10000)
	if e = fk.initRedemption(fresh, img); e != nil {
		t.Fatal(e)
	}
	out, ok, e := redemption.GetRequest(sdkReader{fresh.KVStore(fk.storeKey)}, id)
	if e != nil || !ok || out.State != redemption.Locked {
		t.Fatal(out, e)
	}
	var image withdrawalImage
	if json.Unmarshal(img, &image) != nil {
		t.Fatal("image")
	}
	image.Rows = append(image.Rows, image.Rows[0])
	badImg, _ := json.Marshal(image)
	fresh2, k2, _ := withdrawalFixture(t)
	if k2.initRedemption(fresh2, badImg) == nil {
		t.Fatal("duplicate snapshot row")
	}
}
func TestWithdrawalFailureRollbackAndDisabledCancellation(t *testing.T) {
	ctx, k, msg := withdrawalFixture(t)
	f := k.WithRedemption(escrowStub{k: k, fail: true})
	if _, e := NewMsgServerImpl(f).RequestWithdrawal(ctx, msg); e == nil {
		t.Fatal("bank error")
	}
	n, _ := k.redemptionBank.WithdrawalEscrowSat(ctx)
	if n != 0 {
		t.Fatal("partial lock")
	}
	if total, _ := redemption.GetTotals(sdkReader{ctx.KVStore(k.storeKey)}); total.Open != 0 {
		t.Fatal(total)
	}
	r, e := NewMsgServerImpl(k).RequestWithdrawal(ctx, msg)
	if e != nil {
		t.Fatal(e)
	}
	params, _ := k.ModuleParams(ctx)
	params.Withdrawal.Enabled = false
	b, _ := json.Marshal(params)
	ctx.KVStore(k.storeKey).Set(moduleParamsKey, b)
	// An exact retry is harmless while disabled, and the owner can still cancel.
	if _, e = NewMsgServerImpl(k).RequestWithdrawal(ctx, msg); e != nil {
		t.Fatal(e)
	}
	if _, e = NewMsgServerImpl(k).CancelWithdrawal(ctx, &types.MsgCancelWithdrawal{Owner: msg.Owner, RequestId: r.Request.RequestId}); e != nil {
		t.Fatal(e)
	}
}

func TestWithdrawalUsesCanonicalReinclusionNotOriginalCredit(t *testing.T) {
	ctx, k, proof, credit := remintedPositionFixture(t)
	if _, e := NewMsgServerImpl(k).SubmitTxEvidence(ctx, proof); e != nil {
		t.Fatal(e)
	}
	op := classification.Outpoint{Vout: credit.Vout}
	copy(op.Genesis[:], credit.TxRef.BitcoinGenesis)
	copy(op.TxID[:], credit.TxRef.Txid)
	ref, e := k.withdrawalCanonicalRef(ctx, op)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(ref.BlockHash[:], proof.BlockHash) || bytes.Equal(ref.BlockHash[:], credit.TxRef.BlockHash) {
		t.Fatal("stale credit inclusion selected")
	}
}

func TestWithdrawalLaterMessageFailureDiscardsOuterTransaction(t *testing.T) {
	ctx, k, msg := withdrawalFixture(t)
	outer, _ := ctx.CacheContext()
	if _, e := NewMsgServerImpl(k).RequestWithdrawal(outer, msg); e != nil {
		t.Fatal(e)
	}
	if _, e := NewMsgServerImpl(k).RequestWithdrawal(outer, nil); e == nil {
		t.Fatal("later message did not fail")
	}
	// The SDK transaction abandons the outer write callback on any later error.
	t0, e := redemption.GetTotals(sdkReader{ctx.KVStore(k.storeKey)})
	if e != nil || t0.Open != 0 || t0.LockedSat != 0 {
		t.Fatal("escaped outer cache", t0, e)
	}
	n, _ := k.redemptionBank.WithdrawalEscrowSat(ctx)
	if n != 0 {
		t.Fatal("bank escaped outer cache")
	}
}
