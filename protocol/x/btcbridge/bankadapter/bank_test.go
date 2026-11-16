package bankadapter

import (
	"bytes"
	"reflect"
	"testing"
	"time"

	"cosmossdk.io/log"
	sdkmath "cosmossdk.io/math"
	"cosmossdk.io/store"
	"cosmossdk.io/store/metrics"
	storetypes "cosmossdk.io/store/types"
	tmproto "github.com/cometbft/cometbft/proto/tendermint/types"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/codec"
	addresscodec "github.com/cosmos/cosmos-sdk/codec/address"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	"github.com/cosmos/cosmos-sdk/runtime"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authkeeper "github.com/cosmos/cosmos-sdk/x/auth/keeper"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	bankkeeper "github.com/cosmos/cosmos-sdk/x/bank/keeper"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/classification"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/kv"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func TestModuleServiceHasNoMintOrBurnEndpoint(t *testing.T) {
	// The concrete migration keeper must remain confined to this service
	// surface. Review this boundary explicitly on any SDK Msg API upgrade.
	allowed := map[string]bool{"Send": true, "MultiSend": true, "UpdateParams": true, "SetSendEnabled": true}
	service := reflect.TypeOf((*banktypes.MsgServer)(nil)).Elem()
	for n := 0; n < service.NumMethod(); n++ {
		if !allowed[service.Method(n).Name] {
			t.Fatalf("review bank module capability boundary: %s", service.Method(n).Name)
		}
	}
}

func adapterFixture(t *testing.T) (sdk.Context, bankkeeper.Keeper, *Issuer, bankkeeper.BaseKeeper) {
	t.Helper()
	db := dbm.NewMemDB()
	t.Cleanup(func() { _ = db.Close() })
	ms := store.NewCommitMultiStore(db, log.NewNopLogger(), metrics.NewNoOpMetrics())
	ak, bk, ck := storetypes.NewKVStoreKey("auth"), storetypes.NewKVStoreKey("bank"), storetypes.NewKVStoreKey("btcbridge")
	for _, k := range []*storetypes.KVStoreKey{ak, bk, ck} {
		ms.MountStoreWithDB(k, storetypes.StoreTypeIAVL, db)
	}
	if e := ms.LoadLatestVersion(); e != nil {
		t.Fatal(e)
	}
	reg := codectypes.NewInterfaceRegistry()
	authtypes.RegisterInterfaces(reg)
	banktypes.RegisterInterfaces(reg)
	cdc := codec.NewProtoCodec(reg)
	authority := authtypes.NewModuleAddress("gov").String()
	prefix := sdk.GetConfig().GetBech32AccountAddrPrefix()
	account := authkeeper.NewAccountKeeper(cdc, runtime.NewKVStoreService(ak), authtypes.ProtoBaseAccount, map[string][]string{types.ModuleName: {authtypes.Minter, authtypes.Burner}, "bridge": {authtypes.Minter}, "transfer": {authtypes.Minter, authtypes.Burner}}, addresscodec.NewBech32Codec(prefix), prefix, authority)
	base := bankkeeper.NewBaseKeeper(cdc, runtime.NewKVStoreService(bk), account, map[string]bool{}, authority, log.NewNopLogger())
	general, issuer := New(base, ck)
	// Service registration/migration needs the concrete SDK type, but even
	// that private module copy must not grant arbitrary BTC mint authority.
	var moduleInterface bankkeeper.Keeper = ModuleKeeper(base)
	if _, ok := moduleInterface.(bankkeeper.BaseKeeper); !ok {
		t.Fatal("bank module lost the concrete migration keeper")
	}
	ctx := sdk.NewContext(ms, tmproto.Header{Height: 1, Time: time.Unix(2000000000, 0)}, false, log.NewNopLogger())
	if e := account.Params.Set(ctx, authtypes.DefaultParams()); e != nil {
		t.Fatal(e)
	}
	if e := base.SetParams(ctx, banktypes.DefaultParams()); e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{types.ModuleName, "bridge", "transfer"} {
		account.GetModuleAccount(ctx, name)
	}
	if e := moduleInterface.MintCoins(ctx, "bridge", sdk.NewCoins(sdk.NewInt64Coin(issuance.RestrictedDenom, 1))); e == nil {
		t.Fatal("module migration copy allowed BTC mint")
	}
	return ctx, general, issuer, base
}
func TestRestrictedMintBurnAndPrivateCredit(t *testing.T) {
	ctx, general, issuer, _ := adapterFixture(t)
	coin := sdk.NewCoins(sdk.NewInt64Coin(issuance.RestrictedDenom, 1000))
	for _, name := range []string{"bridge", "transfer", types.ModuleName} {
		if e := general.MintCoins(ctx, name, coin); e == nil {
			t.Fatalf("general mint allowed: %s", name)
		}
	}
	if e := general.BurnCoins(ctx, "transfer", coin); e == nil {
		t.Fatal("BTC burn allowed")
	}
	// Existing non-BTC mint/burn behavior is unchanged.
	old := sdk.NewCoins(sdk.NewInt64Coin("uusdc", 10))
	if e := general.MintCoins(ctx, "transfer", old); e != nil {
		t.Fatal(e)
	}
	if e := general.BurnCoins(ctx, "transfer", old); e != nil {
		t.Fatal(e)
	}
	cfg := issuance.TestConfig()
	cfg.Enabled = true
	gen := cfg.Binding.Genesis
	txid := gen
	txid[0] ^= 1
	block := gen
	block[0] ^= 2
	owner := sdk.AccAddress(bytes.Repeat([]byte{42}, 20))
	p := issuance.Plan{Outpoint: classification.Outpoint{Genesis: gen, TxID: txid}, Recipient: owner.String(), AmountSat: 1000, Ref: evidence.Ref{Genesis: gen, TxID: txid, BlockHash: block}, RuleVersion: 1}
	if e := issuer.MintForCredit(ctx, p); e == nil {
		t.Fatal("mint without journal allowed")
	}
	cache, commit := ctx.CacheContext()
	w := writer{cache.KVStore(issuer.key)}
	_, e := issuance.Credit(w, cfg, p, 1, func(_ kv.Writer, p issuance.Plan) error {
		if e := issuer.MintForCredit(cache, p); e != nil {
			return e
		}
		if e := issuer.MintForCredit(cache, p); e == nil {
			t.Fatal("authorization reused")
		}
		return issuer.SendCredit(cache, p)
	})
	if e != nil {
		t.Fatal(e)
	}
	commit()
	if got := general.GetBalance(ctx, owner, issuance.RestrictedDenom).Amount; !got.Equal(sdkmath.NewInt(1000)) {
		t.Fatal(got)
	}
	if n, e := issuer.SupplySat(ctx); e != nil || n != 1000 {
		t.Fatal(n, e)
	}
}
func TestBindingMetadata(t *testing.T) {
	ctx, general, issuer, _ := adapterFixture(t)
	b := issuance.TestConfig().Binding
	if e := issuer.ValidateBinding(ctx, b); e == nil {
		t.Fatal("missing metadata accepted")
	}
	general.SetDenomMetaData(ctx, banktypes.Metadata{Base: b.Denom, Display: "tbtc", DenomUnits: []*banktypes.DenomUnit{{Denom: b.Denom, Exponent: 0}, {Denom: "tbtc", Exponent: 8}}})
	if e := issuer.ValidateBinding(ctx, b); e != nil {
		t.Fatal(e)
	}
}
func TestSettlementBurnIsMarkedAndExact(t *testing.T) {
	ctx, general, issuer, base := adapterFixture(t)
	coin := sdk.NewCoins(sdk.NewInt64Coin(issuance.RestrictedDenom, 6000))
	if e := general.BurnCoins(ctx, types.ModuleName, coin); e == nil {
		t.Fatal("public burn accepted naxabtc")
	}
	if e := issuer.BurnLockedWithdrawal(ctx, 6000); e == nil {
		t.Fatal("unmarked burn accepted")
	}
	if e := base.MintCoins(ctx, types.ModuleName, coin); e != nil {
		t.Fatal(e)
	}
	if e := issuer.BurnLockedWithdrawal(types.ContextWithSettlementBurn(ctx, 1000), 6000); e == nil {
		t.Fatal("mismatched burn amount accepted")
	}
	if e := issuer.BurnLockedWithdrawal(types.ContextWithSettlementBurn(ctx, 6000), 6000); e != nil {
		t.Fatal(e)
	}
	if n, e := issuer.SupplySat(ctx); e != nil || n != 0 {
		t.Fatal(n, e)
	}
}
