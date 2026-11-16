package cli

import (
	"encoding/hex"
	"fmt"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/client/tx"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/spf13/cobra"
)

func tssHex(s string, size int) ([]byte, error) {
	if len(s) != 2*size {
		return nil, fmt.Errorf("expected %d-byte public identifier", size)
	}
	return hex.DecodeString(s)
}
func addTSSTx(root *cobra.Command) {
	cmd := &cobra.Command{Use: "submit-tss-activation [task-id-hex] [public-certificate-hex]", Short: "Submit public TSS preparation evidence; chain verification controls activation", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		id, e := tssHex(args[0], 32)
		if e != nil {
			return e
		}
		if len(args[1]) == 0 || len(args[1]) > 2*65536 {
			return fmt.Errorf("public certificate must be 1..65536 bytes")
		}
		cert, e := hex.DecodeString(args[1])
		if e != nil {
			return e
		}
		ctx, e := client.GetClientTxContext(cmd)
		if e != nil {
			return e
		}
		m := &types.MsgSubmitTSSActivation{Sender: ctx.GetFromAddress().String(), TaskId: id, Certificate: cert}
		if e = m.ValidateBasic(); e != nil {
			return e
		}
		return tx.GenerateOrBroadcastTxCLI(ctx, cmd.Flags(), m)
	}}
	flags.AddTxFlagsToCmd(cmd)
	root.AddCommand(cmd)
}
func addTSSQuery(root *cobra.Command) {
	cmd := &cobra.Command{Use: "tss-state", Short: "Query public TSS committee and at most 32 tasks at the selected SDK height", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		req := &types.QueryTSSStateRequest{}
		for name, dest := range map[string]*[]byte{"wallet-id": &req.WalletId, "task-id": &req.TaskId} {
			v, _ := cmd.Flags().GetString(name)
			if v != "" {
				b, e := tssHex(v, 32)
				if e != nil {
					return e
				}
				*dest = b
			}
		}
		req.AfterSequence, _ = cmd.Flags().GetUint64("after-sequence")
		ctx, e := client.GetClientQueryContext(cmd)
		if e != nil {
			return e
		}
		out, e := types.NewQueryClient(ctx).TSSState(cmd.Context(), req)
		if e != nil {
			return e
		}
		return ctx.PrintProto(out)
	}}
	cmd.Flags().String("wallet-id", "", "Optional 32-byte wallet ID in hex")
	cmd.Flags().String("task-id", "", "Optional exact task ID in hex")
	cmd.Flags().Uint64("after-sequence", 0, "Last observed sequence; use a fixed --height for pagination")
	flags.AddQueryFlagsToCmd(cmd)
	root.AddCommand(cmd)
}
