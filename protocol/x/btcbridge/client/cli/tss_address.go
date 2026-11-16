package cli

import (
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/client/tx"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/spf13/cobra"
	"strconv"
)

func addTSSAddressTx(root *cobra.Command) {
	policy := &cobra.Command{Use: "configure-tss-address-policy [wallet-id-hex] [root-id-hex] [expected-policy-version]", Short: "Build a governance-only address policy using an already activated public root", Args: cobra.ExactArgs(3), RunE: func(cmd *cobra.Command, args []string) error {
		c, e := client.GetClientTxContext(cmd)
		if e != nil {
			return e
		}
		wallet, e := tssHex(args[0], 32)
		if e != nil {
			return e
		}
		root, e := tssHex(args[1], 32)
		if e != nil {
			return e
		}
		version, e := strconv.ParseUint(args[2], 10, 64)
		if e != nil {
			return e
		}
		authority, _ := cmd.Flags().GetString("authority")
		if authority == "" {
			authority = c.GetFromAddress().String()
		}
		enabled, _ := cmd.Flags().GetBool("enabled")
		m := &types.MsgConfigureTSSAddressPolicy{Authority: authority, ExpectedPolicyVersion: version, WalletId: wallet, RootId: root, GenerationRule: 1, Enabled: enabled}
		if e = m.ValidateBasic(); e != nil {
			return e
		}
		return tx.GenerateOrBroadcastTxCLI(c, cmd.Flags(), m)
	}}
	policy.Flags().String("authority", "", "Governance module account for proposal payloads; ordinary accounts cannot execute this message")
	policy.Flags().Bool("enabled", false, "Explicitly enable new derived address allocations")
	finalize := &cobra.Command{Use: "finalize-derived-deposit-address [request-id] [recipient]", Short: "Complete a stored public-root address request using the chain's selected scan-start block", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		c, e := client.GetClientTxContext(cmd)
		if e != nil {
			return e
		}
		id, e := strconv.ParseUint(args[0], 10, 64)
		if e != nil {
			return e
		}
		m := &types.MsgFinalizeDerivedDepositAddress{Sender: c.GetFromAddress().String(), Recipient: args[1], RequestId: id}
		if e = m.ValidateBasic(); e != nil {
			return e
		}
		return tx.GenerateOrBroadcastTxCLI(c, cmd.Flags(), m)
	}}
	for _, cmd := range []*cobra.Command{policy, finalize} {
		flags.AddTxFlagsToCmd(cmd)
		root.AddCommand(cmd)
	}
}
func addTSSAddressQuery(root *cobra.Command) {
	cmd := &cobra.Command{Use: "tss-address-policy", Short: "Query committed address policy and safety latch at the selected SDK height", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		c, e := client.GetClientQueryContext(cmd)
		if e != nil {
			return e
		}
		r, e := types.NewQueryClient(c).TSSAddressPolicy(cmd.Context(), &types.QueryTSSAddressPolicyRequest{})
		if e != nil {
			return e
		}
		return c.PrintProto(r)
	}}
	flags.AddQueryFlagsToCmd(cmd)
	root.AddCommand(cmd)
}
