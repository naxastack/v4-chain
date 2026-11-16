package cli

import (
	"fmt"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/spf13/cobra"
)

func addPaymentBroadcastQuery(root *cobra.Command) {
	cmd := &cobra.Command{Use: "withdrawal-payment-candidates", Short: "Query a bounded page of signed unpaid permit IDs", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		limit, _ := cmd.Flags().GetUint32("limit")
		if limit < 1 || limit > 8 {
			return fmt.Errorf("limit must be 1..8")
		}
		key, _ := cmd.Flags().GetString("page-key")
		var raw []byte
		var e error
		if key != "" {
			raw, e = tssHex(key, 32)
			if e != nil {
				return e
			}
		}
		c, e := client.GetClientQueryContext(cmd)
		if e != nil {
			return e
		}
		out, e := types.NewQueryClient(c).WithdrawalPaymentCandidates(cmd.Context(), &types.QueryWithdrawalPaymentCandidatesRequest{Limit: limit, PageKey: raw})
		if e != nil {
			return e
		}
		return c.PrintProto(out)
	}}
	cmd.Flags().Uint32("limit", 8, "Page size, at most 8")
	cmd.Flags().String("page-key", "", "Last scanned permit ID in hexadecimal")
	flags.AddQueryFlagsToCmd(cmd)
	root.AddCommand(cmd)
}
