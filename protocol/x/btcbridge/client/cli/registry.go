package cli

import (
	"encoding/hex"
	"fmt"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/client/tx"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/scriptpolicy"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/spf13/cobra"
	"strconv"
)

// Registry commands accept public evidence only; never a key or selected tip.
func addRegistryTx(root *cobra.Command) {
	request := &cobra.Command{Use: "request-deposit-address", Short: "Request the signing account's permanent regtest address under the configured registry mode", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		c, e := client.GetClientTxContext(cmd)
		if e != nil {
			return e
		}
		network, _ := cmd.Flags().GetString("bitcoin-network")
		rule, _ := cmd.Flags().GetUint32("rule-version")
		m := &types.MsgRequestDepositAddress{Sender: c.GetFromAddress().String(), Network: network, RuleVersion: rule}
		if e = m.ValidateBasic(); e != nil {
			return e
		}
		return tx.GenerateOrBroadcastTxCLI(c, cmd.Flags(), m)
	}}
	finalize := &cobra.Command{Use: "finalize-deposit-address [request-id] [recipient] [script-hex] [custody-key-id] [derivation-reference] [generation-reference] [key-epoch]", Short: "Finalize approved public evidence using the actual accepted tip", Args: cobra.ExactArgs(7), RunE: func(cmd *cobra.Command, args []string) error {
		c, e := client.GetClientTxContext(cmd)
		if e != nil {
			return e
		}
		id, e := strconv.ParseUint(args[0], 10, 64)
		if e != nil {
			return e
		}
		epoch, e := strconv.ParseUint(args[6], 10, 64)
		if e != nil {
			return e
		}
		if len(args[2]) != 44 {
			return fmt.Errorf("P2WPKH script must have 44 hex characters")
		}
		script, e := hex.DecodeString(args[2])
		if e != nil {
			return e
		}
		network, _ := cmd.Flags().GetString("bitcoin-network")
		rule, _ := cmd.Flags().GetUint32("rule-version")
		m := &types.MsgFinalizeDepositAddress{Sender: c.GetFromAddress().String(), Network: network, RuleVersion: rule, RequestId: id, Evidence: types.ApprovedAddress{Recipient: args[1], Script: script, CustodyKeyId: args[3], DerivationReference: args[4], GenerationReference: args[5], KeyEpoch: epoch, RuleVersion: rule}}
		if e = m.ValidateBasic(); e != nil {
			return e
		}
		return tx.GenerateOrBroadcastTxCLI(c, cmd.Flags(), m)
	}}
	for _, c := range []*cobra.Command{request, finalize} {
		c.Flags().String("bitcoin-network", "regtest", "Approved Bitcoin network")
		c.Flags().Uint32("rule-version", 1, "Approved rule version")
		flags.AddTxFlagsToCmd(c)
		root.AddCommand(c)
	}
}
func addRegistryQueries(root *cobra.Command) {
	for _, lookup := range []bool{false, true} {
		isLookup := lookup
		use := "deposit-address [recipient]"
		if isLookup {
			use = "lookup-script [script-hex]"
		}
		c := &cobra.Command{Use: use, Short: "Query committed permanent binding and safety state at an SDK height", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			c, e := client.GetClientQueryContext(cmd)
			if e != nil {
				return e
			}
			network, _ := cmd.Flags().GetString("bitcoin-network")
			q := types.NewQueryClient(c)
			var r proto.Message
			if isLookup {
				if len(args[0]) != 44 && len(args[0]) != 68 {
					return fmt.Errorf("expected P2WPKH or P2TR script hex")
				}
				s, e := hex.DecodeString(args[0])
				if e != nil {
					return e
				}
				if e = scriptpolicy.ValidateControlledScript(s); e != nil {
					return e
				}
				ref, err := readSnapshotRef(cmd, c)
				if err != nil {
					return err
				}
				r, e = q.LookupScript(cmd.Context(), &types.QueryLookupScriptRequest{Script: s, Network: network, Snapshot: ref})
			} else {
				r, e = q.DepositAddress(cmd.Context(), &types.QueryDepositAddressRequest{Recipient: args[0], Network: network})
			}
			if e != nil {
				return e
			}
			return c.PrintProto(r)
		}}
		c.Flags().String("bitcoin-network", "regtest", "Approved Bitcoin network")
		if isLookup {
			c.Flags().String("snapshot-ref", "", "Exact response snapshot JSON; requires matching --height")
		}
		flags.AddQueryFlagsToCmd(c)
		root.AddCommand(c)
	}
}
