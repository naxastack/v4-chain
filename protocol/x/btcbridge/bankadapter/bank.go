// Package bankadapter confines the test BTC mint capability to btcbridge.
package bankadapter

import (
	"context"
	"errors"

	sdkmath "cosmossdk.io/math"
	storetypes "cosmossdk.io/store/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	bankkeeper "github.com/cosmos/cosmos-sdk/x/bank/keeper"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

type creditPlanKey struct{}
type writer struct{ store storetypes.KVStore }

func (w writer) Get(k []byte) ([]byte, error) { return w.store.Get(k), nil }
func (w writer) Put(k, v []byte) error        { w.store.Set(k, v); return nil }
func (w writer) Delete(k []byte) error        { w.store.Delete(k); return nil }

type guardedBank struct{ bankkeeper.Keeper }

// ModuleKeeper preserves the SDK's concrete migration keeper requirement.
// Only x/bank module wiring may use this copy: its Msg service has no mint or
// burn endpoint. All business consumers must retain the guarded Keeper below.
func ModuleKeeper(base bankkeeper.BaseKeeper) bankkeeper.BaseKeeper {
	return base.WithMintCoinsRestriction(func(_ context.Context, coins sdk.Coins) error {
		if !coins.AmountOf(issuance.RestrictedDenom).IsZero() {
			return issuance.ErrPermission
		}
		return nil
	})
}

func (g guardedBank) BurnCoins(ctx context.Context, module string, coins sdk.Coins) error {
	if !coins.AmountOf(issuance.RestrictedDenom).IsZero() {
		return issuance.ErrPermission
	}
	return g.Keeper.BurnCoins(ctx, module, coins)
}

type Issuer struct {
	bank bankkeeper.Keeper
	key  storetypes.StoreKey
}

// New creates two copies. The unrestricted base must not escape app wiring.
func New(base bankkeeper.BaseKeeper, key storetypes.StoreKey) (bankkeeper.Keeper, *Issuer) {
	general := ModuleKeeper(base)
	restricted := base.WithMintCoinsRestriction(func(ctx context.Context, coins sdk.Coins) error {
		p, ok := ctx.Value(creditPlanKey{}).(issuance.Plan)
		if !ok || len(coins) != 1 || coins[0].Denom != issuance.RestrictedDenom || !coins[0].Amount.Equal(sdkmath.NewInt(p.AmountSat)) {
			return issuance.ErrPermission
		}
		sdkctx := sdk.UnwrapSDKContext(ctx)
		pending, found, e := issuance.GetCredit(writer{sdkctx.KVStore(key)}, p.Outpoint)
		if e != nil {
			return e
		}
		if !found || pending.State != "pending" || !pending.MintConsumed || pending.Plan != p {
			return issuance.ErrPermission
		}
		return nil
	})
	return guardedBank{general}, &Issuer{restricted, key}
}
func (i *Issuer) ValidateBinding(ctx sdk.Context, b issuance.AssetBinding) error {
	metadata, ok := i.bank.GetDenomMetaData(ctx, b.Denom)
	if !ok || metadata.Base != b.Denom || metadata.Display != "tbtc" {
		return issuance.ErrConfig
	}
	base, display := false, false
	for _, u := range metadata.DenomUnits {
		if u == nil {
			return issuance.ErrConfig
		}
		if u.Denom == b.Denom && u.Exponent == 0 {
			base = true
		}
		if u.Denom == metadata.Display && u.Exponent == 8 {
			display = true
		}
	}
	if !base || !display {
		return issuance.ErrConfig
	}
	return nil
}
func (i *Issuer) MintForCredit(ctx sdk.Context, p issuance.Plan) error {
	if e := issuance.ConsumeMintAuthorization(writer{ctx.KVStore(i.key)}, p); e != nil {
		return e
	}
	ctx = ctx.WithValue(creditPlanKey{}, p)
	return i.bank.MintCoins(ctx, types.ModuleName, sdk.NewCoins(sdk.NewCoin(issuance.RestrictedDenom, sdkmath.NewInt(p.AmountSat))))
}
func (i *Issuer) SendCredit(ctx sdk.Context, p issuance.Plan) error {
	owner, e := sdk.AccAddressFromBech32(p.Recipient)
	if e != nil {
		return e
	}
	return i.bank.SendCoinsFromModuleToAccount(ctx, types.ModuleName, owner, sdk.NewCoins(sdk.NewCoin(issuance.RestrictedDenom, sdkmath.NewInt(p.AmountSat))))
}
func (i *Issuer) SupplySat(ctx sdk.Context) (int64, error) {
	a := i.bank.GetSupply(ctx, issuance.RestrictedDenom).Amount
	if !a.IsInt64() {
		return 0, errors.New("BTC supply exceeds int64")
	}
	return a.Int64(), nil
}

var _ bankkeeper.Keeper = guardedBank{}
