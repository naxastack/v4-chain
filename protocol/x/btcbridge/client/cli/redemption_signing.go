package cli

import (
	"fmt"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/client/tx"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/spf13/cobra"
	"io"
	"os"
	"strconv"
	"strings"
)

func addSigningTx(root *cobra.Command) {
	for _, name := range []string{"authorize-withdrawal", "start-withdrawal-sign-attempt", "submit-withdrawal-signature"} {
		name := name
		cmd := &cobra.Command{Use: name + " [request-or-permit-id] [plan-id-or-signers-or-signed-tx-file]", Short: "Submit a paid immutable withdrawal signing operation; never broadcast Bitcoin", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
			c, e := client.GetClientTxContext(cmd)
			if e != nil {
				return e
			}
			id, e := tssHex(args[0], 32)
			if e != nil {
				return e
			}
			var m interface {
				proto.Message
				ValidateBasic() error
			}
			switch name {
			case "authorize-withdrawal":
				plan, e := tssHex(args[1], 32)
				if e != nil {
					return e
				}
				m = &types.MsgAuthorizeWithdrawal{Sender: c.GetFromAddress().String(), RequestId: id, PlanId: plan}
			case "start-withdrawal-sign-attempt":
				parts := strings.Split(args[1], ",")
				if len(parts) < 2 || len(parts) > 4 {
					return fmt.Errorf("expected 2..4 ordered signer slots")
				}
				var signers []uint32
				for _, p := range parts {
					n, e := strconv.ParseUint(p, 10, 16)
					if e != nil {
						return e
					}
					signers = append(signers, uint32(n))
				}
				m = &types.MsgStartWithdrawalSignAttempt{Sender: c.GetFromAddress().String(), PermitId: id, Signers: signers}
			case "submit-withdrawal-signature":
				f, e := os.Open(args[1])
				if e != nil {
					return e
				}
				defer f.Close()
				raw, e := io.ReadAll(io.LimitReader(f, 8193))
				if e != nil {
					return e
				}
				m = &types.MsgSubmitWithdrawalSignature{Sender: c.GetFromAddress().String(), PermitId: id, SignedTx: raw}
			}
			if e = m.ValidateBasic(); e != nil {
				return e
			}
			return tx.GenerateOrBroadcastTxCLI(c, cmd.Flags(), m)
		}}
		flags.AddTxFlagsToCmd(cmd)
		root.AddCommand(cmd)
	}
}
func addSigningQuery(root *cobra.Command) {
	for _, name := range []string{"withdrawal-permit", "withdrawal-sign-attempt", "withdrawal-signed"} {
		name := name
		cmd := &cobra.Command{Use: name + " [request-or-permit-id]", Short: "Query committed public signing material; complete signatures may authorize Bitcoin spending", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			c, e := client.GetClientQueryContext(cmd)
			if e != nil {
				return e
			}
			id, e := tssHex(args[0], 32)
			if e != nil {
				return e
			}
			q := types.NewQueryClient(c)
			var out proto.Message
			switch name {
			case "withdrawal-permit":
				out, e = q.WithdrawalPermit(cmd.Context(), &types.QueryWithdrawalPermitRequest{RequestId: id})
			case "withdrawal-sign-attempt":
				out, e = q.WithdrawalSignAttempt(cmd.Context(), &types.QueryWithdrawalSignAttemptRequest{PermitId: id})
			case "withdrawal-signed":
				out, e = q.WithdrawalSigned(cmd.Context(), &types.QueryWithdrawalSignedRequest{PermitId: id})
			}
			if e != nil {
				return e
			}
			return c.PrintProto(out)
		}}
		flags.AddQueryFlagsToCmd(cmd)
		root.AddCommand(cmd)
	}
}
