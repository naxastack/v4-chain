package keeper

import (
	"github.com/dydxprotocol/v4-chain/protocol/indexer/indexer_manager"
	"math/big"
	"testing"

	"cosmossdk.io/log"
	"cosmossdk.io/store"
	"cosmossdk.io/store/metrics"
	storetypes "cosmossdk.io/store/types"
	tmproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/x/assets/types"
)

func btcAssetFixture(t *testing.T) (sdk.Context, Keeper, types.Asset) {
	t.Helper()
	db := dbm.NewMemDB()
	t.Cleanup(func() { _ = db.Close() })
	ms := store.NewCommitMultiStore(db, log.NewNopLogger(), metrics.NewNoOpMetrics())
	key := storetypes.NewKVStoreKey(types.StoreKey)
	ms.MountStoreWithDB(key, storetypes.StoreTypeIAVL, db)
	if e := ms.LoadLatestVersion(); e != nil {
		t.Fatal(e)
	}
	k := Keeper{cdc: codec.NewProtoCodec(codectypes.NewInterfaceRegistry()), storeKey: key, indexerEventManager: indexer_manager.NewIndexerEventManagerNoop()}
	ctx := sdk.NewContext(ms, tmproto.Header{Height: 1}, false, log.NewNopLogger())
	asset := types.Asset{Id: 2, Symbol: "TBTC", Denom: "naxabtc", DenomExponent: -8, AtomicResolution: -8}
	k.setAsset(ctx, asset)
	return ctx, k, asset
}
func TestBTCAssetActualQuantumConversion(t *testing.T) {
	ctx, k, asset := btcAssetFixture(t)
	for _, n := range []int64{1, 100000001, classification.MaxMoneySat} {
		converted, coin, e := k.ConvertAssetToCoin(ctx, asset.Id, big.NewInt(n))
		if e != nil || converted.Cmp(big.NewInt(n)) != 0 || coin.Amount.Int64() != n || coin.Denom != asset.Denom {
			t.Fatal(n, converted, coin, e)
		}
	}
}
func TestBTCPolicyCreateAndUpdateCannotEnablePerpetual(t *testing.T) {
	ctx, k, asset := btcAssetFixture(t)
	p := types.AssetPolicy{AssetId: asset.Id, Status: types.AssetPolicyStatus_ASSET_POLICY_STATUS_ACTIVE, WithdrawalsEnabled: true, PerpetualEnabled: true}
	if e := k.CreateAssetPolicy(ctx, p); e != types.ErrAssetPerpetualDisabled {
		t.Fatal(e)
	}
	if _, exists := k.GetAssetPolicy(ctx, asset.Id); exists {
		t.Fatal("failed creation wrote state")
	}
	p.PerpetualEnabled = false
	if e := k.CreateAssetPolicy(ctx, p); e != nil {
		t.Fatal(e)
	}
	before, _ := k.GetAssetPolicyState(ctx, asset.Id)
	p.PerpetualEnabled = true
	if e := k.UpdateAssetPolicy(ctx, p); e != types.ErrAssetPerpetualDisabled {
		t.Fatal(e)
	}
	after, _ := k.GetAssetPolicyState(ctx, asset.Id)
	actual, _ := k.GetAssetPolicy(ctx, asset.Id)
	if before != after || actual.PerpetualEnabled {
		t.Fatal("rejected update mutated policy")
	}
	k.setAsset(ctx, types.AssetUsdc)
	if e := k.CreateAssetPolicy(ctx, types.AssetPolicyUsdc); e != nil {
		t.Fatal("USDC policy changed", e)
	}
}
