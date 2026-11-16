package bankadapter

import (
	sdkmath "cosmossdk.io/math"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/issuance"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func coins(n uint64) (sdk.Coins, error) {
	if n == 0 || n > redemption.MaxMoney {
		return nil, redemption.ErrInvalid
	}
	return sdk.NewCoins(sdk.NewCoin(issuance.RestrictedDenom, sdkmath.NewIntFromUint64(n))), nil
}
func (i *Issuer) LockWithdrawal(ctx sdk.Context, owner string, n uint64) error {
	a, e := sdk.AccAddressFromBech32(owner)
	if e != nil {
		return e
	}
	c, e := coins(n)
	if e != nil {
		return e
	}
	return i.bank.SendCoinsFromAccountToModule(ctx, a, types.ModuleName, c)
}
func (i *Issuer) RefundWithdrawal(ctx sdk.Context, owner string, n uint64) error {
	a, e := sdk.AccAddressFromBech32(owner)
	if e != nil {
		return e
	}
	c, e := coins(n)
	if e != nil {
		return e
	}
	return i.bank.SendCoinsFromModuleToAccount(ctx, types.ModuleName, a, c)
}
func (i *Issuer) WithdrawalEscrowSat(ctx sdk.Context) (uint64, error) {
	a := i.bank.GetBalance(ctx, authtypes.NewModuleAddress(types.ModuleName), issuance.RestrictedDenom).Amount
	if !a.IsUint64() {
		return 0, redemption.ErrState
	}
	return a.Uint64(), nil
}
func (i *Issuer) BurnLockedWithdrawal(ctx sdk.Context, n uint64) error {
	marked, ok := types.SettlementBurnAmount(ctx)
	if !ok || marked != n {
		return issuance.ErrPermission
	}
	c, e := coins(n)
	if e != nil {
		return e
	}
	return i.bank.BurnCoins(ctx, types.ModuleName, c)
}
