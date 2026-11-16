package app

import (
	"context"
	"cosmossdk.io/store/rootmulti"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg"
	"io"

	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/ledgeraudit"
	btctypes "github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	satypes "github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
)

// ExportBitcoinLedgerAudit reads one explicitly loaded, committed SDK version.
// It is an offline test audit, not a genesis export or recovery snapshot.
func (app *App) ExportBitcoinLedgerAudit(ctx sdk.Context, callCtx context.Context, w io.Writer) error {
	store, ok := app.CommitMultiStore().(*rootmulti.Store)
	if !ok || ctx.BlockHeight() <= 0 {
		return errors.New("audit requires a committed root multistore")
	}
	info, e := store.GetCommitInfo(ctx.BlockHeight())
	if e != nil {
		return e
	}
	if info == nil || info.Version != ctx.BlockHeight() || len(info.Hash()) != 32 {
		return errors.New("audit committed version mismatch")
	}
	ctx = ctx.WithBlockTime(info.Timestamp)
	status, e := app.BtcBridgeKeeper.Status(ctx)
	if e != nil {
		return e
	}
	p, e := app.BtcBridgeKeeper.ModuleParams(ctx)
	if e != nil {
		return e
	}
	assets := map[uint32]string{}
	denoms := map[string]bool{}
	for _, a := range app.AssetsKeeper.GetAllAssets(ctx) {
		if denoms[a.Denom] {
			return errors.New("duplicate asset denom")
		}
		assets[a.Id] = a.Denom
		denoms[a.Denom] = true
	}
	if status.Tip.Height < 0 {
		return errors.New("negative Bitcoin tip")
	}
	h := ledgeraudit.Header{Version: 1, ChainID: ctx.ChainID(), Height: uint64(info.Version), AppHash: hex.EncodeToString(info.Hash()), Network: p.HeaderConfig().Network, Genesis: chaincfg.RegressionNetParams.GenesisHash.String(), TipHash: status.Tip.Hash.String(), TipHeight: uint32(status.Tip.Height), Depth: p.EffectiveEvidenceParams().ConfirmationDepth, Denom: "naxabtc", Escrow: authtypes.NewModuleAddress(btctypes.ModuleName).String(), Pool: satypes.ModuleAddress.String(), Assets: assets}
	a, e := ledgeraudit.NewWriter(w, h)
	if e != nil {
		return e
	}
	if e = app.BtcBridgeKeeper.ExportLedgerAuditRows(ctx, callCtx, func(key []byte, value json.RawMessage) error { return a.Add("bridge", key, []byte(value)) }); e != nil {
		return e
	}
	var fault error
	app.BankKeeper.IterateAllBalances(ctx, func(address sdk.AccAddress, coin sdk.Coin) bool {
		if fault = callCtx.Err(); fault != nil {
			return true
		}
		if !denoms[coin.Denom] {
			return false
		}
		b := ledgeraudit.Balance{Address: address.String(), Denom: coin.Denom, Amount: coin.Amount.String()}
		fault = a.Add("bank", []byte(b.Address+"/"+b.Denom), b)
		return fault != nil
	})
	if fault != nil {
		return fault
	}
	for denom := range denoms {
		if e = a.Add("supply", []byte(denom), app.BankKeeper.GetSupply(ctx, denom).Amount.String()); e != nil {
			return e
		}
	}
	app.SubaccountsKeeper.ForEachSubaccount(ctx, func(sa satypes.Subaccount) bool {
		if fault = callCtx.Err(); fault != nil {
			return true
		}
		if sa.Id == nil || len(sa.PerpetualPositions) > 0 {
			fault = errors.New("audit fixture requires explicit perpetual accounting before exporting perpetual positions")
			return true
		}
		pool, e := app.SubaccountsKeeper.GetCollateralPoolForSubaccount(ctx, *sa.Id)
		if e != nil {
			fault = e
			return true
		}
		for _, pos := range sa.AssetPositions {
			p := ledgeraudit.Position{Owner: sa.Id.Owner, Number: sa.Id.Number, AssetID: pos.AssetId, Pool: pool.String(), Amount: pos.GetBigQuantums().String(), Reserved: pos.StatefulReservedQuantums.BigInt().String()}
			if fault = a.Add("position", []byte(fmt.Sprintf("%s/%d/%d", p.Owner, p.Number, p.AssetID)), p); fault != nil {
				return true
			}
		}
		return false
	})
	if fault != nil {
		return fault
	}
	return a.Finish()
}
