package cmd

import (
	"context"
	"errors"
	"io"
	"os"

	sdk "github.com/cosmos/cosmos-sdk/types"
	dydxapp "github.com/dydxprotocol/v4-chain/protocol/app"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/ledgeraudit"
	"github.com/spf13/cobra"
)

func ExportBTCLedgerAuditCmd() *cobra.Command {
	return exportBTCAuditCmd("export-btc-ledger-audit", "Export a bounded public ledger audit from a stopped isolated node", func(app *dydxapp.App, ctx sdk.Context, callCtx context.Context, w io.Writer) error {
		return app.ExportBitcoinLedgerAudit(ctx, callCtx, w)
	})
}
func VerifyBTCLedgerAuditCmd() *cobra.Command {
	return &cobra.Command{Use: "verify-btc-ledger-audit [file]", Short: "Independently recompute isolated public ledger totals (no node/database access)", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		info, e := os.Lstat(args[0])
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() || info.Size() > ledgeraudit.MaxBytes {
			return errors.New("audit input must be a bounded regular file")
		}
		f, e := os.Open(args[0])
		if e != nil {
			return e
		}
		defer f.Close()
		r, e := ledgeraudit.ReadAndAudit(f)
		if e != nil {
			return e
		}
		return ledgeraudit.EncodeReport(cmd.OutOrStdout(), r)
	}}
}
