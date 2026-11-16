package keeper

import (
	"bytes"
	"encoding/json"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/wire"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

// Copy a public unit fixture, rebinding its chain domain. This is NOT live DKG.
func addressRootForExistingState(t *testing.T, ctx sdk.Context, k Keeper) (Keeper, types.MsgConfigureTSSAddressPolicy) {
	t.Helper()
	source, sk, m := derivedAddressFixture(t)
	c, ok, e := sk.CurrentTSSCommittee(source, m.WalletId)
	if e != nil || !ok {
		t.Fatal(e)
	}
	raw, e := c.Marshal()
	if e != nil {
		t.Fatal(e)
	}
	ctx.KVStore(k.storeKey).Set(tssCommitteeKey(false, m.WalletId), raw)
	var public maintenance.PublicContext
	if e = json.Unmarshal(source.KVStore(sk.storeKey).Get(publicContextKey(m.WalletId)), &public); e != nil {
		t.Fatal(e)
	}
	public.NetworkID = TSSNetworkID(ctx.ChainID(), c.BitcoinGenesis, m.WalletId)
	raw, e = json.Marshal(public)
	if e != nil {
		t.Fatal(e)
	}
	ctx.KVStore(k.storeKey).Set(publicContextKey(m.WalletId), raw)
	return k.WithTSSAuthority(m.Authority), m
}
func TestSDKLegacyMigrationAndBothControlDomains(t *testing.T) {
	ctx, k, proofs, credit := creditFixture(t)
	k, policy := addressRootForExistingState(t, ctx, k)
	if _, e := k.ConfigureTSSAddressPolicy(ctx, policy); e != nil {
		t.Fatal(e)
	}
	server := NewMsgServerImpl(k)
	chris := sdk.AccAddress(bytes.Repeat([]byte{9}, 20)).String()
	req, e := server.RequestDepositAddress(ctx, &types.MsgRequestDepositAddress{Sender: chris, Network: "regtest", RuleVersion: 1})
	if e != nil || req.Address.RequestId != 101 || req.Address.RegistrationId != 101 || req.Address.AllocationIndex != 0 {
		t.Fatal(req, e)
	}
	bobReq, e := server.RequestDepositAddress(ctx, &types.MsgRequestDepositAddress{Sender: credit.Sender, Network: "regtest", RuleVersion: 1})
	if e != nil || bobReq.Address.RequestId != 2 || bobReq.Address.RegistryFormat == 2 {
		t.Fatal("legacy owner received TSS address", bobReq, e)
	}
	entry, found, e := registry.LegacyEntryForOwner(newSDKStore(ctx, k.storeKey, true), sdk.MustAccAddressFromBech32(credit.Sender))
	if e != nil || !found {
		t.Fatal(e)
	}
	oldCfg, e := registry.Settings(newSDKStore(ctx, k.storeKey, true))
	if e != nil {
		t.Fatal(e)
	}
	finalized, e := server.FinalizeDepositAddress(ctx, &types.MsgFinalizeDepositAddress{Sender: oldCfg.Generators[0], Network: "regtest", RuleVersion: 1, RequestId: 2, Evidence: types.ApprovedFromCore(entry)})
	if e != nil || finalized.Address.RegistrationId != 2 {
		t.Fatal(finalized, e)
	}
	for _, p := range proofs {
		if _, e = server.SubmitTxEvidence(ctx, p); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = server.CreditDeposit(ctx, credit); e != nil {
		t.Fatal("old deposit regressed", e)
	}
	// A new TSS external deposit uses the same proof/classification/credit gate.
	state, e := k.Status(ctx)
	if e != nil {
		t.Fatal(e)
	}
	head, e := k.Header(ctx, state.Tip.Hash)
	if e != nil {
		t.Fatal(e)
	}
	var parent wire.BlockHeader
	if e = parent.Deserialize(bytes.NewReader(head.Raw)); e != nil {
		t.Fatal(e)
	}
	prev := wire.NewMsgTx(2)
	prev.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: chainhash.Hash{90}}, nil, nil))
	prev.AddTxOut(wire.NewTxOut(2000, []byte{0x51}))
	deposit := wire.NewMsgTx(2)
	deposit.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: prev.TxHash()}, nil, nil))
	deposit.AddTxOut(wire.NewTxOut(1000, req.Address.Script))
	a := mineTx(parent, prev)
	b := mineTx(a, deposit)
	tip := mine(b, 80)
	ctx = ctx.WithBlockHeight(3)
	if _, e = k.SubmitHeaders(ctx, [][]byte{raw(a), raw(b), raw(tip)}); e != nil {
		t.Fatal(e)
	}
	ctx = ctx.WithBlockHeight(4)
	pa, pb := proof(prev, a, credit.Sender), proof(deposit, b, credit.Sender)
	for _, p := range []*types.MsgSubmitTxEvidence{pa, pb} {
		if _, e = server.SubmitTxEvidence(ctx, p); e != nil {
			t.Fatal(e)
		}
	}
	msg := &types.MsgCreditDeposit{Sender: credit.Sender, TxRef: &types.TxEvidenceRef{BitcoinGenesis: pb.BitcoinGenesis, BlockHash: pb.BlockHash, Txid: copyTxHash(deposit.TxHash())}, PrevoutRefs: []types.TxEvidenceRef{{BitcoinGenesis: pa.BitcoinGenesis, BlockHash: pa.BlockHash, Txid: copyTxHash(prev.TxHash())}}, RuleVersion: 1}
	result, e := server.CreditDeposit(ctx, msg)
	if e != nil || result.Credit.Recipient != chris || result.Credit.AmountSat != 1000 {
		t.Fatal(result, e)
	}
	duplicate, e := server.CreditDeposit(ctx, msg)
	if e != nil || !duplicate.AlreadyCredited {
		t.Fatal(duplicate, e)
	}
	// Spending an approved TSS input into a legacy address is internal, not a
	// second external deposit. A v1-only control view would get this wrong.
	spend := wire.NewMsgTx(2)
	spend.AddTxIn(wire.NewTxIn(&wire.OutPoint{Hash: deposit.TxHash()}, nil, nil))
	spend.AddTxOut(wire.NewTxOut(1000, proofOutputScript(t, proofs[1])))
	sblock := mineTx(tip, spend)
	stip := mine(sblock, 81)
	ctx = ctx.WithBlockHeight(5)
	if _, e = k.SubmitHeaders(ctx, [][]byte{raw(sblock), raw(stip)}); e != nil {
		t.Fatal(e)
	}
	ctx = ctx.WithBlockHeight(6)
	sp := proof(spend, sblock, credit.Sender)
	if _, e = server.SubmitTxEvidence(ctx, sp); e != nil {
		t.Fatal(e)
	}
	internal := &types.MsgCreditDeposit{Sender: credit.Sender, TxRef: &types.TxEvidenceRef{BitcoinGenesis: sp.BitcoinGenesis, BlockHash: sp.BlockHash, Txid: copyTxHash(spend.TxHash())}, PrevoutRefs: []types.TxEvidenceRef{*msg.TxRef}, RuleVersion: 1}
	ref, prevs, e := internal.CoreRefs()
	if e != nil {
		t.Fatal(e)
	}
	decision, _, _, e := k.ResolveClassificationFacts(ctx, ref, prevs)
	if e != nil || decision.Kind != classification.Controlled || decision.Outputs[0].EligibleForCreditChecks {
		t.Fatal(decision, e)
	}
	if _, e = server.CreditDeposit(ctx, internal); e == nil {
		t.Fatal("internal transfer minted again")
	}
	supply, e := (bankStub{k: k}).SupplySat(ctx)
	if e != nil || supply != 2000 {
		t.Fatal("unexpected supply", supply, e)
	}
}
func proofOutputScript(t *testing.T, p *types.MsgSubmitTxEvidence) []byte {
	t.Helper()
	var tx wire.MsgTx
	if e := tx.Deserialize(bytes.NewReader(p.RawTx)); e != nil {
		t.Fatal(e)
	}
	return tx.TxOut[0].PkScript
}

func copyTxHash(h chainhash.Hash) []byte { return bytes.Clone(h[:]) }
