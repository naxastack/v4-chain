package keeper

import (
	"runtime"
	"testing"
	"time"

	storetypes "cosmossdk.io/store/types"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/headers"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func TestMaximumHeaderCapacityOnlineBudget(t *testing.T) {
	start := time.Now()
	p := params()
	core, e := headers.New(p.Headers)
	if e != nil {
		t.Fatal(e)
	}
	h := chaincfg.RegressionNetParams.GenesisBlock.Header
	var early []byte
	for count := 1; count < 100000; {
		var batch [][]byte
		for len(batch) < 128 && count < 100000 {
			h = mine(h, byte(count))
			batch = append(batch, raw(h))
			if count == 10 {
				early = raw(h)
			}
			count++
		}
		if _, e = core.Submit(batch, time.Unix(2000000000, 0)); e != nil {
			t.Fatal(e)
		}
	}
	data, e := core.Export()
	if e != nil {
		t.Fatal(e)
	}
	ctx, k := fixture(t)
	g := types.DefaultGenesis()
	g.Params.Enabled = true
	g.HeaderSnapshot = data
	if e = k.InitModuleGenesis(ctx, *g); e != nil {
		t.Fatal(e)
	}
	meter := storetypes.NewInfiniteGasMeter()
	if s, e := k.Status(ctx.WithGasMeter(meter)); e != nil || s.Tip.Height != 99999 {
		t.Fatal("capacity status", e)
	}
	statusGas := meter.GasConsumed()
	if statusGas > 12000 {
		t.Fatalf("unbounded status gas=%d", statusGas)
	}
	meter = storetypes.NewInfiniteGasMeter()
	if _, e = k.SubmitHeaders(ctx.WithGasMeter(meter), [][]byte{early}); e != nil {
		t.Fatal(e)
	}
	duplicateGas := meter.GasConsumed()
	if duplicateGas > 40000 {
		t.Fatalf("old duplicate loaded history: %d", duplicateGas)
	}
	meter = storetypes.NewInfiniteGasMeter()
	r, e := k.SubmitHeaders(ctx.WithGasMeter(meter), [][]byte{raw(mine(h, 77))})
	if e != nil || !r.RecoveryRequired || r.Tip.Height != 99999 {
		t.Fatal("capacity breach", e)
	}
	recoveryGas := meter.GasConsumed()
	if recoveryGas > 150000 {
		t.Fatalf("capacity recovery gas=%d", recoveryGas)
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	t.Logf("headers=100000 snapshot_bytes=%d status_gas=%d old_duplicate_gas=%d recovery_gas=%d elapsed=%s heap_alloc=%d", len(data), statusGas, duplicateGas, recoveryGas, time.Since(start), mem.HeapAlloc)
}
func TestMaximumBatchOnlineBudget(t *testing.T) {
	ctx, k := fixture(t)
	initChain(t, ctx, k, params())
	h := chaincfg.RegressionNetParams.GenesisBlock.Header
	var batch [][]byte
	for i := 0; i < 128; i++ {
		h = mine(h, byte(i))
		batch = append(batch, raw(h))
	}
	meter := storetypes.NewInfiniteGasMeter()
	r, e := k.SubmitHeaders(ctx.WithGasMeter(meter), batch)
	if e != nil || r.Tip.Height != 128 {
		t.Fatal("maximum batch", e)
	}
	if meter.GasConsumed() > 3000000 {
		t.Fatalf("maximum batch gas=%d", meter.GasConsumed())
	}
	t.Logf("batch=128 gas=%d", meter.GasConsumed())
}
