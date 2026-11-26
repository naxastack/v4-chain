package cli

import (
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/dydxprotocol/v4-chain/protocol/x/subaccounts/types"
	"github.com/spf13/cobra"
)

func CmdQueryBusinessAccounts() *cobra.Command {
	cmd := &cobra.Command{Use: "business-accounts [owner]", Short: "Query the owner's spot business account", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		ctx, err := client.GetClientQueryContext(cmd)
		if err != nil {
			return err
		}
		result, err := types.NewQueryClient(ctx).BusinessAccounts(cmd.Context(), &types.QueryBusinessAccountsRequest{Owner: args[0]})
		if err != nil {
			return err
		}
		return ctx.PrintProto(result)
	}}
	flags.AddQueryFlagsToCmd(cmd)
	return cmd
}
