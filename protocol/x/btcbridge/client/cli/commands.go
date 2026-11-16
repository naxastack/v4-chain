package cli

import (
	"encoding/hex"
	"fmt"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/client/tx"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/spf13/cobra"
)

func GetTxCmd() *cobra.Command {
	root := &cobra.Command{Use: types.ModuleName, Short: "Bitcoin header transactions (isolated regtest only)", DisableFlagParsing: true, RunE: client.ValidateCmd}
	cmd := &cobra.Command{Use: "submit-headers [header-hex]...", Short: "Submit 1..128 exact 80-byte Bitcoin headers; inspect recovery_required in the result", Args: cobra.RangeArgs(1, 128), RunE: func(cmd *cobra.Command, args []string) error {
		ctx, e := client.GetClientTxContext(cmd)
		if e != nil {
			return e
		}
		network, e := cmd.Flags().GetString("bitcoin-network")
		if e != nil {
			return e
		}
		rule, e := cmd.Flags().GetUint32("rule-version")
		if e != nil {
			return e
		}
		msg := &types.MsgSubmitHeaders{Sender: ctx.GetFromAddress().String(), Network: network, RuleVersion: rule}
		for _, arg := range args {
			if len(arg) != 160 {
				return fmt.Errorf("header must contain 160 hex characters")
			}
			h, e := hex.DecodeString(arg)
			if e != nil {
				return e
			}
			msg.Headers = append(msg.Headers, h)
		}
		if e = msg.ValidateBasic(); e != nil {
			return e
		}
		return tx.GenerateOrBroadcastTxCLI(ctx, cmd.Flags(), msg)
	}}
	cmd.Flags().String("bitcoin-network", "regtest", "Frozen Bitcoin network")
	cmd.Flags().Uint32("rule-version", 1, "Frozen Bitcoin validation rule")
	flags.AddTxFlagsToCmd(cmd)
	root.AddCommand(cmd)
	addRegistryTx(root)
	addEvidenceTx(root)
	addIssuanceTx(root)
	addTSSTx(root)
	addRedemptionTx(root)
	addTSSAddressTx(root)
	return root
}
func GetQueryCmd() *cobra.Command {
	root := &cobra.Command{Use: types.ModuleName, Short: "Query Bitcoin headers, not issuance authorization", DisableFlagParsing: true, RunE: client.ValidateCmd}
	statusCmd := &cobra.Command{Use: "status", Short: "Query selected tip, configuration and recovery readiness", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, args []string) error {
		ctx, e := client.GetClientQueryContext(cmd)
		if e != nil {
			return e
		}
		out, e := types.NewQueryClient(ctx).Status(cmd.Context(), &types.QueryStatusRequest{})
		if e != nil {
			return e
		}
		return ctx.PrintProto(out)
	}}
	headerCmd := &cobra.Command{Use: "header [bitcoin-display-hash]", Short: "Query header and guarded confirmations using standard Bitcoin display hash", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if len(args[0]) != 64 {
			return fmt.Errorf("Bitcoin hash must contain 64 hex characters")
		}
		hash, e := chainhash.NewHashFromStr(args[0])
		if e != nil {
			return e
		}
		ctx, e := client.GetClientQueryContext(cmd)
		if e != nil {
			return e
		}
		out, e := types.NewQueryClient(ctx).Header(cmd.Context(), &types.QueryHeaderRequest{Hash: hash[:]})
		if e != nil {
			return e
		}
		return ctx.PrintProto(out)
	}}
	flags.AddQueryFlagsToCmd(statusCmd)
	flags.AddQueryFlagsToCmd(headerCmd)
	root.AddCommand(statusCmd, headerCmd)
	addRegistryQueries(root)
	addRegistryV2Queries(root)
	addSnapshotQueries(root)
	addTSSQuery(root)
	addRedemptionQuery(root)
	addTSSAddressQuery(root)
	addEvidenceQuery(root)
	addIssuanceQueries(root)
	return root
}
