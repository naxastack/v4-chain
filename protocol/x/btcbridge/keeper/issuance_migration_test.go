package keeper

import (
	"encoding/json"
	"testing"
)

func TestExplicitLegacyFactsMigration(t *testing.T) {
	ctx, k, proofs, msg := creditFixture(t)
	p, e := k.ModuleParams(ctx)
	if e != nil {
		t.Fatal(e)
	}
	p.Issuance.Enabled = false
	data, _ := json.Marshal(p)
	ctx.KVStore(k.storeKey).Set(moduleParamsKey, data)
	for _, proof := range proofs {
		if _, e = NewMsgServerImpl(k).SubmitTxEvidence(ctx, proof); e != nil {
			t.Fatal(e)
		}
	}
	g, e := k.ExportModuleGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if len(g.IssuanceSnapshot) != 0 {
		t.Fatal("disabled issuance changed legacy evidence semantics")
	}
	g.Params.Issuance.Enabled = true
	target, k2 := fixture(t)
	target = target.WithChainID(ctx.ChainID())
	k2 = k2.WithIssuance(assetStub{}, bankStub{k: k2})
	if e = k2.InitModuleGenesis(target, *g); e == nil {
		t.Fatal("legacy issuance silently enabled")
	}
	g.MigrateLegacyFacts = true
	if e = k2.InitModuleGenesis(target, *g); e != nil {
		t.Fatal(e)
	}
	result, e := NewMsgServerImpl(k2).CreditDeposit(target, msg)
	if e != nil || result.AlreadyCredited || result.Credit.AmountSat != 1000 {
		t.Fatal(result, e)
	}
}
