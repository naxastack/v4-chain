package keeper

import (
	"errors"
	"github.com/btcsuite/btcd/chaincfg"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

func TestEvidenceSimulationUsesNextExecutionHeight(t *testing.T) {
	ctx, k, msg := evidenceFixture(t)
	// Header submission committed at H=1. Simulation sees that committed height,
	// whereas the next real transaction will execute at H=2.
	sim, _ := ctx.WithBlockHeight(1).WithExecMode(sdk.ExecModeSimulate).CacheContext()
	if _, e := NewMsgServerImpl(k).SubmitTxEvidence(sim, msg); e != nil {
		t.Fatal("next-block gas simulation rejected", e)
	}
	h := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 80)
	if _, e := k.SubmitHeaders(sim, [][]byte{raw(h)}); !errors.Is(e, types.ErrMixedBTCBlock) {
		t.Fatal("simulation bypasses mixed-block protection", e)
	}
}

func TestEvidencePinnedSDKCheckStateSimulation(t *testing.T) {
	ctx, k, msg := evidenceFixture(t)
	// The pinned a212821 SDK's getContextForTx(simulate) branches checkState
	// without setting ExecModeSimulate. Ordinary CheckTx never executes messages.
	sim, _ := ctx.WithBlockHeight(1).WithIsCheckTx(true).CacheContext()
	if _, e := NewMsgServerImpl(k).SubmitTxEvidence(sim, msg); e != nil {
		t.Fatal("pinned SDK gas simulation rejected", e)
	}
	h := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 81)
	if _, e := k.SubmitHeaders(sim, [][]byte{raw(h)}); !errors.Is(e, types.ErrMixedBTCBlock) {
		t.Fatal("mixed simulation accepted", e)
	}
}
