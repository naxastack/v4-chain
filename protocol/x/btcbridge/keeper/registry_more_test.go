package keeper

import (
	"bytes"
	storetypes "cosmossdk.io/store/types"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg"
	sdk "github.com/cosmos/cosmos-sdk/types"
	query "github.com/cosmos/cosmos-sdk/types/query"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"testing"
)

func TestRegistryHundredUsersGasAndReload(t *testing.T) {
	ctx, k := fixture(t)
	ctx = ctx.WithChainID("naxa-capacity").WithHeaderHash(bytes.Repeat([]byte{8}, 32))
	cfg := types.DefaultRegistryConfig(ctx.ChainID())
	cfg.Enabled = true
	for i := 0; i < 100; i++ {
		owner := sdk.AccAddress(bytes.Repeat([]byte{byte(i + 1)}, 20)).String()
		s := append([]byte{0, 20}, bytes.Repeat([]byte{byte(i + 1)}, 20)...)
		cfg.Entries = append(cfg.Entries, types.ApprovedAddress{Recipient: owner, Script: s, CustodyKeyId: "synthetic-test-root", DerivationReference: fmt.Sprintf("path-%03d", i), GenerationReference: fmt.Sprintf("test-proof-%03d", i), KeyEpoch: 1, RuleVersion: 1})
		cfg.ControlScripts = append(cfg.ControlScripts, s)
	}
	cfg.Generators = []string{cfg.Entries[0].Recipient}
	g := types.DefaultGenesis()
	g.Params.Enabled = true
	g.Registry = &types.RegistryGenesis{Config: cfg}
	if e := k.InitModuleGenesis(ctx, *g); e != nil {
		t.Fatal(e)
	}
	var maxRequest, maxFinalize uint64
	for _, v := range cfg.Entries {
		meter := storetypes.NewGasMeter(2000000)
		r := requestAddress(t, ctx.WithGasMeter(meter), k, v)
		if meter.GasConsumed() > maxRequest {
			maxRequest = meter.GasConsumed()
		}
		meter = storetypes.NewGasMeter(2000000)
		if _, e := finalizeAddress(ctx.WithGasMeter(meter), k, cfg, r.Address.RequestId, v); e != nil {
			t.Fatal(e)
		}
		if meter.GasConsumed() > maxFinalize {
			maxFinalize = meter.GasConsumed()
		}
	}
	before, e := k.ExportModuleGenesis(ctx)
	if e != nil {
		t.Fatal(e)
	}
	ms := ctx.MultiStore().(storetypes.CommitMultiStore)
	id := ms.Commit()
	if e = ms.LoadVersion(id.Version); e != nil {
		t.Fatal(e)
	}
	after, e := k.ExportModuleGenesis(ctx)
	if e != nil || !bytes.Equal(before.Registry.Snapshot, after.Registry.Snapshot) {
		t.Fatal("SDK commit/reload changed registry", e)
	}
	q, e := NewQueryServer(k).LookupScript(ctx, &types.QueryLookupScriptRequest{Script: cfg.Entries[99].Script})
	if e != nil || q.Address.RegistryVersion != 100 || q.Address.RegistrationId != 100 {
		t.Fatal("capacity lookup", e)
	}
	// The next header forks away from the genesis checkpoint only with an invalid
	// network, which cannot be submitted; ordinary extension must keep all bindings.
	h := mine(chaincfg.RegressionNetParams.GenesisBlock.Header, 93)
	if _, e = k.SubmitHeaders(ctx, [][]byte{raw(h)}); e != nil {
		t.Fatal(e)
	}
	t.Logf("users=100 max_request_gas=%d max_finalize_gas=%d snapshot_bytes=%d committed_version=%d", maxRequest, maxFinalize, len(after.Registry.Snapshot), id.Version)
	if e = k.SealRegistryBlock(ctx); e != nil {
		t.Fatal(e)
	}
	meter := storetypes.NewGasMeter(2000000)
	page, e := NewQueryServer(k).RegistrySnapshot(ctx.WithGasMeter(meter), &types.QueryRegistrySnapshotRequest{Pagination: &query.PageRequest{Limit: 50}})
	if e != nil || len(page.Addresses) != 50 || page.Pagination.Total != 100 {
		t.Fatal("bounded full page", e)
	}
	t.Logf("users=100 snapshot_page50_gas=%d controls=%d cursor_bytes=%d", meter.GasConsumed(), len(page.ControlScripts), len(page.Pagination.NextKey))
	meter = storetypes.NewGasMeter(2000000)
	changes, e := NewQueryServer(k).RegistryChanges(ctx.WithGasMeter(meter), &types.QueryRegistryChangesRequest{Snapshot: &page.Snapshot, ToVersion: 100, Pagination: &query.PageRequest{Limit: 50}})
	if e != nil || len(changes.Addresses) != 50 {
		t.Fatal("changes page", e)
	}
	t.Logf("users=100 changes_page50_gas=%d", meter.GasConsumed())
}

func TestRegistryActualWriteGasFailureRollsBack(t *testing.T) {
	ctx, k, c := registryFixture(t, 100)
	req := requestAddress(t, ctx, k, c.Entries[0])
	before, e := registry.Export(newSDKStore(ctx, k.storeKey, true))
	if e != nil {
		t.Fatal(e)
	}
	events := len(ctx.EventManager().Events())
	hit := false
	for _, gas := range []uint64{1000, 5000, 10000, 20000, 30000, 40000} {
		tx, _ := ctx.CacheContext()
		meter := storetypes.NewGasMeter(gas)
		limited := tx.WithGasMeter(meter)
		panicked := false
		func() {
			defer func() {
				if r := recover(); r != nil {
					if _, ok := r.(storetypes.ErrorOutOfGas); !ok {
						panic(r)
					}
					panicked = true
				}
			}()
			_, err := finalizeAddress(limited, k, c, req.Address.RequestId, c.Entries[0])
			if err != nil {
				t.Fatal(err)
			}
		}()
		if panicked {
			hit = true
		}
		after, e := registry.Export(newSDKStore(ctx, k.storeKey, true))
		if e != nil || !bytes.Equal(before, after) || len(ctx.EventManager().Events()) != events {
			t.Fatal("gas failure/discard leaked state", e)
		}
	}
	if !hit {
		t.Fatal("no gas failure injected")
	}
}

func TestRegistryDisabledAndMissingHead(t *testing.T) {
	ctx, k, c := registryFixture(t, 100)
	req := requestAddress(t, ctx, k, c.Entries[0])
	prefixes := [][]byte{[]byte("btc/headers/v1/meta")}
	// Remove the actual header metadata only in a discarded cache, not the parent.
	for _, p := range prefixes {
		tx, _ := ctx.CacheContext()
		tx.KVStore(k.storeKey).Delete(p)
		if _, e := finalizeAddress(tx, k, c, req.Address.RequestId, c.Entries[0]); e == nil {
			t.Fatal("missing head accepted")
		}
	}
	other, k2 := fixture(t)
	if e := k2.InitModuleGenesis(other, *types.DefaultGenesis()); e != nil {
		t.Fatal(e)
	}
	if _, e := NewMsgServerImpl(k2).RequestDepositAddress(other, &types.MsgRequestDepositAddress{Sender: c.Entries[0].Recipient, Network: "regtest", RuleVersion: 1}); e == nil {
		t.Fatal("disabled request accepted")
	}
}
