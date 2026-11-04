package keeper

import (
	"bytes"
	"encoding/json"
	"testing"

	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func TestCreditSnapshotAndSupplyAudit(t *testing.T) {
	ctx, k, proofs, msg := creditFixture(t)
	server := NewMsgServerImpl(k)
	for _, p := range proofs {
		if _, e := server.SubmitTxEvidence(ctx, p); e != nil {
			t.Fatal(e)
		}
	}
	ref, prevs, _ := msg.CoreRefs()
	if _, needs, e := k.ResolveAdmissionMaterial(ctx, []sdk.Msg{msg}); e != nil || len(needs) != 2 {
		t.Fatalf("stored funding refs omitted: %+v %v", needs, e)
	}
	if result, _, _, e := k.ResolveClassificationFacts(ctx, ref, prevs); e != nil || !result.Outputs[0].EligibleForCreditChecks {
		t.Fatal(result, e)
	}
	if _, e := server.CreditDeposit(ctx, msg); e != nil {
		t.Fatal(e)
	}
	exported, e := k.ExportModuleGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	fresh, k2 := fixture(t)
	fresh = fresh.WithChainID(ctx.ChainID())
	k2 = k2.WithIssuance(assetStub{}, bankStub{k: k2, initialSupply: 1000})
	// The real host imports bank genesis separately before btcbridge. This stub
	// explicitly restores that independent bank state for the supply cross-check.
	if e = k2.InitModuleGenesis(fresh, *exported); e != nil {
		t.Fatal(e)
	}
	again, e := k2.ExportModuleGenesis(fresh)
	if e != nil || !bytes.Equal(exported.IssuanceSnapshot, again.IssuanceSnapshot) {
		t.Fatal("issuance snapshot changed", e)
	}
	result, e := NewMsgServerImpl(k2).CreditDeposit(fresh, msg)
	if e != nil || !result.AlreadyCredited {
		t.Fatal(result, e)
	}
	bad, k3 := fixture(t)
	bad = bad.WithChainID(ctx.ChainID())
	k3 = k3.WithIssuance(assetStub{}, bankStub{k: k3})
	if e = k3.InitModuleGenesis(bad, *exported); e == nil {
		t.Fatal("unbacked bank supply mismatch accepted")
	}
	var image issuanceImage
	if e = json.Unmarshal(exported.IssuanceSnapshot, &image); e != nil {
		t.Fatal(e)
	}
	for i := range image.Entries {
		if string(image.Entries[i].Key) == issuance.Prefix+"counter" {
			image.Entries[i].Value = []byte(`{"Height":0,"WindowID":0,"BlockSat":0,"WindowSat":0}`)
		}
	}
	tampered := *exported
	tampered.IssuanceSnapshot, _ = json.Marshal(image)
	quotaCtx, k4 := fixture(t)
	quotaCtx = quotaCtx.WithChainID(ctx.ChainID())
	k4 = k4.WithIssuance(assetStub{}, bankStub{k: k4, initialSupply: 1000})
	if e = k4.InitModuleGenesis(quotaCtx, tampered); e == nil {
		t.Fatal("reset issuance quota counter accepted")
	}
}
func TestDiscardedSourceLossDoesNotBecomeFact(t *testing.T) {
	ctx, k, proofs, msg := creditFixture(t)
	server := NewMsgServerImpl(k)
	for _, p := range proofs {
		if _, e := server.SubmitTxEvidence(ctx, p); e != nil {
			t.Fatal(e)
		}
	}
	outer, _ := ctx.CacheContext()
	// A discarded SDK transaction cannot leave a source-loss pause behind.
	ref, _, _ := msg.CoreRefs()
	op := classification.Outpoint{Genesis: ref.Genesis, TxID: ref.TxID, Vout: msg.Vout}
	if e := issuance.InvalidateSource(sdkWriter{sdkReader{outer.KVStore(k.storeKey)}}, op, "known_spent"); e != nil {
		t.Fatal(e)
	}
	result, e := server.CreditDeposit(ctx, msg)
	if e != nil || result.AlreadyCredited {
		t.Fatal("discarded state blocked credit", result, e)
	}
	if _, e = NewQueryServer(k).Journal(ctx, &types.QueryJournalRequest{Limit: 101}); e == nil {
		t.Fatal("unbounded journal query")
	}
}
func TestCreditSimulationUsesFutureExecutionHeight(t *testing.T) {
	ctx, k, proofs, msg := creditFixture(t)
	server := NewMsgServerImpl(k)
	for _, p := range proofs {
		if _, e := server.SubmitTxEvidence(ctx, p); e != nil {
			t.Fatal(e)
		}
	}
	cache, _ := ctx.CacheContext()
	cache = cache.WithIsCheckTx(true)
	result, e := server.CreditDeposit(cache, msg)
	if e != nil || result.Credit.Height != uint64(ctx.BlockHeight()+1) {
		t.Fatal(result, e)
	}
	n, _ := (bankStub{k: k}).SupplySat(ctx)
	if n != 0 {
		t.Fatal("simulation cache leaked")
	}
}
