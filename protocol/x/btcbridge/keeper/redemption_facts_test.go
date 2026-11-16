package keeper

import (
	"bytes"
	"encoding/json"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

func spendableFixture(t *testing.T) (sdk.Context, Keeper, classification.Outpoint) {
	ctx, k, msg := withdrawalFixture(t)
	address, e := NewMsgServerImpl(k).RequestDepositAddress(ctx, &types.MsgRequestDepositAddress{Sender: msg.Owner, Network: "regtest", RuleVersion: 1})
	if e != nil {
		t.Fatal(e)
	}
	// Build authenticated external funding and one derived-address deposit.
	h := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 1)
	prev := wire.NewMsgTx(2)
	prev.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{88}}, nil, nil))
	prev.AddTxOut(wire.NewTxOut(12000, []byte{0x51}))
	dep := wire.NewMsgTx(2)
	dep.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: prev.TxHash()}, nil, nil))
	dep.AddTxOut(wire.NewTxOut(10000, address.Address.Script))
	a := mineTx(h, prev)
	b := mineTx(a, dep)
	tip := mine(b, 9)
	ctx = ctx.WithBlockHeight(2)
	if _, e = k.SubmitHeaders(ctx, [][]byte{raw(a), raw(b), raw(tip)}); e != nil {
		t.Fatal(e)
	}
	ctx = ctx.WithBlockHeight(3)
	server := NewMsgServerImpl(k)
	pm, dm := proof(prev, a, msg.Owner), proof(dep, b, msg.Owner)
	for _, m := range []*types.MsgSubmitTxEvidence{pm, dm} {
		if _, e = server.SubmitTxEvidence(ctx, m); e != nil {
			t.Fatal(e)
		}
	}
	depID, prevID := dep.TxHash(), prev.TxHash()
	credit := &types.MsgCreditDeposit{Sender: msg.Owner, TxRef: &types.TxEvidenceRef{BitcoinGenesis: dm.BitcoinGenesis, BlockHash: dm.BlockHash, Txid: depID[:]}, RuleVersion: 1, PrevoutRefs: []types.TxEvidenceRef{{BitcoinGenesis: pm.BitcoinGenesis, BlockHash: pm.BlockHash, Txid: prevID[:]}}}
	if _, e = server.CreditDeposit(ctx, credit); e != nil {
		t.Fatal(e)
	}
	return ctx, k, classification.Outpoint{Genesis: *chaincfg.RegressionNetParams.GenesisHash, TxID: dep.TxHash()}
}
func TestWithdrawalSpendableFactsAndAuthorizationRecheck(t *testing.T) {
	ctx, k, op := spendableFixture(t)
	u, e := k.ResolveSpendableUTXO(ctx, op)
	if e != nil || u.AmountSat != 10000 || len(u.Path) != 2 {
		t.Fatal(u, e)
	}
	controlled, _ := btcutil.NewAddressTaproot(u.Script[2:], &chaincfg.RegressionNetParams)
	owner := sdk.AccAddress(bytes.Repeat([]byte{7}, 20)).String()
	if _, e = NewMsgServerImpl(k).RequestWithdrawal(ctx, &types.MsgRequestWithdrawal{Owner: owner, ClientId: bytes.Repeat([]byte{9}, 16), Destination: controlled.EncodeAddress(), GrossSat: 3000, MinReceiveSat: 2000, MaxFeeSat: 1000}); e == nil {
		t.Fatal("controlled destination accepted")
	}
	w := sdkWriter{sdkReader{ctx.KVStore(k.storeKey)}}
	src, _, _ := issuance.GetSource(w, op)
	key := append([]byte(issuance.Prefix+"source/"), classification.OutpointKey(op)...)
	for _, mut := range []func(*issuance.Source){func(s *issuance.Source) { s.Active = false }, func(s *issuance.Source) { s.Credited = false }, func(s *issuance.Source) { s.Restricted = true }} {
		bad := src
		mut(&bad)
		raw, _ := json.Marshal(bad)
		if e = w.Put(key, raw); e != nil {
			t.Fatal(e)
		}
		if _, e = k.ResolveSpendableUTXO(ctx, op); e == nil {
			t.Fatal("ineligible input")
		}
	}
	raw, _ := json.Marshal(src)
	_ = w.Put(key, raw)
	unknown := op
	unknown.Vout = 7
	if _, e = k.ResolveSpendableUTXO(ctx, unknown); e == nil {
		t.Fatal("unknown source")
	}
	req := redemption.Request{ChainID: ctx.ChainID(), Genesis: op.Genesis, Owner: sdk.AccAddress(bytes.Repeat([]byte{7}, 20)).String(), Script: append([]byte{0x51, 32}, bytes.Repeat([]byte{4}, 32)...), GrossSat: 3000, MinReceiveSat: 2000, MaxFeeSat: 1000, Policy: redemption.DefaultPolicy(), PolicyVersion: 1, CreatedHeight: 3, State: redemption.Locked}
	req.Policy.Enabled = true
	req.ClientID[0] = 1
	req.ID = redemption.RequestID(req)
	if _, _, e = redemption.CreateLocked(w, req, func() error { return k.redemptionBank.LockWithdrawal(ctx, req.Owner, 3000) }); e != nil {
		t.Fatal(e)
	}
	plan, e := redemption.BuildUnsignedPlan(req, []redemption.UTXO{u}, 1, 3)
	if e != nil {
		t.Fatal(e)
	}
	if e = redemption.ReservePlan(w, req.ID, plan); e != nil {
		t.Fatal(e)
	}
	if _, e = k.ValidateForAuthorization(ctx, req.ID, 1); e != nil {
		t.Fatal(e)
	}
	seal, _ := json.Marshal(registrySeal{Chain: ctx.ChainID(), Height: ctx.BlockHeight(), Hash: bytes.Repeat([]byte{9}, 32)})
	ctx.KVStore(k.storeKey).Set(registrySealKey, seal)
	view, e := NewQueryServer(k).WithdrawalPlan(ctx.WithIsCheckTx(true).WithBlockHeight(999), &types.QueryWithdrawalPlanRequest{RequestId: req.ID[:], Revision: 1})
	if e != nil || view.Plan.ValidationStatus != "ReadyForRevalidation" {
		t.Fatal("historical plan used latest context height", view, e)
	}
	ctx.KVStore(k.storeKey).Set(redemption.AuthorizationKey(req.ID), []byte{1})
	if _, e = k.ValidateForAuthorization(ctx, req.ID, 1); e == nil {
		t.Fatal("existing signing permit ignored")
	}
	ctx.KVStore(k.storeKey).Delete(redemption.AuthorizationKey(req.ID))
	if _, e = k.ValidateForAuthorization(ctx.WithBlockHeight(int64(plan.Expiry)), req.ID, 1); e == nil {
		t.Fatal("expired authorization")
	}
	// Maintenance invalidates revalidation, without deleting locked funds.
	ctx.KVStore(k.storeKey).Set(append([]byte("btc/tss/v1/active-task/"), u.WalletID[:]...), []byte{1})
	if _, e = k.ValidateForAuthorization(ctx, req.ID, 1); e == nil {
		t.Fatal("maintenance ignored")
	}
	ctx.KVStore(k.storeKey).Delete(append([]byte("btc/tss/v1/active-task/"), u.WalletID[:]...))
	if e = issuance.PauseForUnauthorizedSpend(w); e != nil {
		t.Fatal(e)
	}
	if _, e = k.ValidateForAuthorization(ctx, req.ID, 1); e == nil {
		t.Fatal("paused reserve")
	}
	if got, _, _ := redemption.GetRequest(w, req.ID); got.State != redemption.Planned {
		t.Fatal("pause released funds")
	}
}

func TestWithdrawalKnownSpendAndConfirmationDepth(t *testing.T) {
	ctx, k, op := spendableFixture(t)
	params, _ := k.ModuleParams(ctx)
	old := params.Evidence.ConfirmationDepth
	params.Evidence.ConfirmationDepth = old + 1
	b, _ := json.Marshal(params)
	ctx.KVStore(k.storeKey).Set(moduleParamsKey, b)
	if _, e := k.ResolveSpendableUTXO(ctx, op); e == nil {
		t.Fatal("insufficient confirmations")
	}
	params.Evidence.ConfirmationDepth = old
	b, _ = json.Marshal(params)
	ctx.KVStore(k.storeKey).Set(moduleParamsKey, b)
	if _, e := k.ResolveSpendableUTXO(ctx, op); e != nil {
		t.Fatal(e)
	}
	h, e := k.evidenceHeaders(ctx)
	if e != nil {
		t.Fatal(e)
	}
	tip, e := h.AcceptedTip()
	if e != nil {
		t.Fatal(e)
	}
	info, e := k.Header(ctx, tip.Hash)
	if e != nil {
		t.Fatal(e)
	}
	var parent wire.BlockHeader
	if e = parent.Deserialize(bytes.NewReader(info.Raw)); e != nil {
		t.Fatal(e)
	}
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: op.TxID, Index: op.Vout}, nil, nil))
	tx.AddTxOut(wire.NewTxOut(9000, []byte{0x51}))
	spent := mineTx(parent, tx)
	end := mine(spent, 77)
	ctx = ctx.WithBlockHeight(4)
	if _, e = k.SubmitHeaders(ctx, [][]byte{raw(spent), raw(end)}); e != nil {
		t.Fatal(e)
	}
	ctx = ctx.WithBlockHeight(5)
	owner := sdk.AccAddress(bytes.Repeat([]byte{7}, 20)).String()
	if _, e = NewMsgServerImpl(k).SubmitTxEvidence(ctx, proof(tx, spent, owner)); e != nil {
		t.Fatal(e)
	}
	if _, e = k.ResolveSpendableUTXO(ctx, op); e == nil {
		t.Fatal("known spent input available")
	}
}
func TestChangeSourceSkipsCredit(t *testing.T) {
	ctx, k, op := spendableFixture(t)
	w := sdkWriter{sdkReader{ctx.KVStore(k.storeKey)}}
	source, ok, e := issuance.GetSource(w, op)
	if e != nil || !ok {
		t.Fatal(e, ok)
	}
	source.Credited = false
	source.Reason = "change"
	raw, _ := json.Marshal(source)
	if e = w.Put(append([]byte(issuance.Prefix+"source/"), classification.OutpointKey(op)...), raw); e != nil {
		t.Fatal(e)
	}
	credit, _, _ := issuance.GetCredit(w, op)
	credit.Plan.AmountSat++
	encoded, _ := json.Marshal(credit)
	if e = w.Put(append([]byte(issuance.Prefix+"credit/"), classification.OutpointKey(op)...), encoded); e != nil {
		t.Fatal(e)
	}
	if _, e = k.ResolveSpendableUTXO(ctx, op); e != nil {
		t.Fatal("change source required a credit", e)
	}
	source.Active = false
	raw, _ = json.Marshal(source)
	_ = w.Put(append([]byte(issuance.Prefix+"source/"), classification.OutpointKey(op)...), raw)
	if _, e = k.ResolveSpendableUTXO(ctx, op); e == nil {
		t.Fatal("inactive change selected")
	}
}
