package keeper

import (
	sdk "github.com/cosmos/cosmos-sdk/types"
	"testing"
)

func TestCreditReadonlyScopeAndHistoricalNeeds(t *testing.T) {
	ctx, k, proofs, credit := creditFixture(t)
	txView, commit := ctx.CacheContext()
	server := NewMsgServerImpl(k)
	for _, p := range proofs {
		if _, e := server.SubmitTxEvidence(txView, p); e != nil {
			t.Fatal(e)
		}
	}
	// Proposal/Finalize preflight sees the pre-execution parent, not the
	// previous SDK transaction's speculative child cache.
	if k.ValidateCreditDependencyScope(ctx, []sdk.Msg{credit}) == nil {
		t.Fatal("cross-transaction speculative evidence admitted")
	}
	combined := []sdk.Msg{proofs[0], proofs[1], credit}
	if e := k.ValidateCreditDependencyScope(ctx, combined); e != nil {
		t.Fatal(e)
	}
	commit()
	historical := ctx.WithBlockHeight(ctx.BlockHeight() + 1)
	if e := k.ValidateCreditDependencyScope(historical, []sdk.Msg{credit}); e != nil {
		t.Fatal(e)
	}
	if _, needs, e := k.ResolveAdmissionMaterial(historical, []sdk.Msg{credit}); e != nil || len(needs) != 2 {
		t.Fatalf("stored uncredited dependencies were not expanded: %d %v", len(needs), e)
	}
}

func TestMaterialProofCountExactBoundary(t *testing.T) {
	ctx, k, proof := evidenceFixture(t)
	msgs := make([]sdk.Msg, 32)
	for i := range msgs {
		msgs[i] = proof
	}
	if _, needs, e := k.ResolveAdmissionMaterial(ctx, msgs); e != nil || len(needs) != 1 {
		t.Fatalf("32 proofs must be accepted with deduplicated needs: %d %v", len(needs), e)
	}
	if _, _, e := k.ResolveAdmissionMaterial(ctx, append(msgs, proof)); e == nil {
		t.Fatal("33 proofs must be rejected")
	}
}
