package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/client/tx"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/spf13/cobra"
	"io"
	"os"
	"strconv"
)

func uintArg(s string) (uint64, error) { return strconv.ParseUint(s, 10, 64) }
func addRedemptionTx(root *cobra.Command) {
	addSigningTx(root)
	addSettlementTx(root)
	configure := &cobra.Command{Use: "configure-withdrawal-params [version]", Short: "Build a governance-only isolated withdrawal policy", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		c, e := client.GetClientTxContext(cmd)
		if e != nil {
			return e
		}
		version, e := uintArg(args[0])
		if e != nil {
			return e
		}
		p := types.DefaultWithdrawalParams()
		p.Version = version
		p.Enabled, _ = cmd.Flags().GetBool("enabled")
		authority, _ := cmd.Flags().GetString("authority")
		if authority == "" {
			authority = c.GetFromAddress().String()
		}
		m := &types.MsgConfigureWithdrawalParams{Authority: authority, Params: p}
		if e = m.ValidateBasic(); e != nil {
			return e
		}
		return tx.GenerateOrBroadcastTxCLI(c, cmd.Flags(), m)
	}}
	configure.Flags().Bool("enabled", false, "Explicitly enable isolated withdrawal requests")
	configure.Flags().String("authority", "", "Governance authority for proposal payloads")
	request := &cobra.Command{Use: "request-withdrawal [btc-address] [gross-sat] [min-receive-sat] [max-fee-sat]", Short: "Lock bank BTC; this does not sign or broadcast Bitcoin", Args: cobra.ExactArgs(4), RunE: func(cmd *cobra.Command, args []string) error {
		c, e := client.GetClientTxContext(cmd)
		if e != nil {
			return e
		}
		nums := make([]uint64, 3)
		for i := range nums {
			nums[i], e = uintArg(args[i+1])
			if e != nil {
				return e
			}
		}
		key, _ := cmd.Flags().GetString("client-id")
		id, e := tssHex(key, 16)
		if e != nil {
			return e
		}
		m := &types.MsgRequestWithdrawal{Owner: c.GetFromAddress().String(), ClientId: id, Destination: args[0], GrossSat: nums[0], MinReceiveSat: nums[1], MaxFeeSat: nums[2]}
		if e = m.ValidateBasic(); e != nil {
			return e
		}
		return tx.GenerateOrBroadcastTxCLI(c, cmd.Flags(), m)
	}}
	request.Flags().String("client-id", "", "16-byte idempotency key in hexadecimal")
	plan := &cobra.Command{Use: "propose-withdrawal-plan [request-id] [inputs.json]", Short: "Propose bounded outpoints; all source facts are checked on chain", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		c, e := client.GetClientTxContext(cmd)
		if e != nil {
			return e
		}
		id, e := tssHex(args[0], 32)
		if e != nil {
			return e
		}
		f, e := os.Open(args[1])
		if e != nil {
			return e
		}
		defer f.Close()
		b, e := io.ReadAll(io.LimitReader(f, 8193))
		if e != nil {
			return e
		}
		if len(b) > 8192 {
			return fmt.Errorf("input file exceeds 8192 bytes")
		}
		var in []struct {
			TxID string `json:"txid"`
			Vout uint32 `json:"vout"`
		}
		d := json.NewDecoder(bytes.NewReader(b))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF || len(in) < 1 || len(in) > 16 {
			return fmt.Errorf("expected 1..16 exact txid/vout objects")
		}
		m := &types.MsgProposeWithdrawalPlan{Sender: c.GetFromAddress().String(), RequestId: id}
		m.FeeRateSatVb, _ = cmd.Flags().GetUint64("fee-rate-sat-vb")
		for _, v := range in {
			h, e := chainhash.NewHashFromStr(v.TxID)
			if e != nil || len(v.TxID) != 64 {
				return fmt.Errorf("invalid display txid")
			}
			m.Inputs = append(m.Inputs, types.WithdrawalOutpoint{Txid: h[:], Vout: v.Vout})
		}
		if e = m.ValidateBasic(); e != nil {
			return e
		}
		return tx.GenerateOrBroadcastTxCLI(c, cmd.Flags(), m)
	}}
	plan.Flags().Uint64("fee-rate-sat-vb", 1, "Integer rate, validated against the request contract")
	for _, revoke := range []bool{false, true} {
		name := "cancel-withdrawal"
		if revoke {
			name = "revoke-withdrawal-plan"
		}
		isRevoke := revoke
		cmd := &cobra.Command{Use: name + " [request-id]", Short: "Owner-only action before any signing permit; never cancels Bitcoin", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			c, e := client.GetClientTxContext(cmd)
			if e != nil {
				return e
			}
			id, e := tssHex(args[0], 32)
			if e != nil {
				return e
			}
			if isRevoke {
				m := &types.MsgRevokeWithdrawalPlan{Owner: c.GetFromAddress().String(), RequestId: id}
				if e = m.ValidateBasic(); e != nil {
					return e
				}
				return tx.GenerateOrBroadcastTxCLI(c, cmd.Flags(), m)
			}
			m := &types.MsgCancelWithdrawal{Owner: c.GetFromAddress().String(), RequestId: id}
			if e = m.ValidateBasic(); e != nil {
				return e
			}
			return tx.GenerateOrBroadcastTxCLI(c, cmd.Flags(), m)
		}}
		flags.AddTxFlagsToCmd(cmd)
		root.AddCommand(cmd)
	}
	for _, c := range []*cobra.Command{configure, request, plan} {
		flags.AddTxFlagsToCmd(c)
		root.AddCommand(c)
	}
}
func addRedemptionQuery(root *cobra.Command) {
	addPaymentBroadcastQuery(root)
	addSigningQuery(root)
	addSettlementQuery(root)
	specs := []struct {
		name string
		n    int
	}{{"withdrawal-params", 0}, {"withdrawal", 1}, {"withdrawal-plan", 2}, {"withdrawal-input", 2}, {"withdrawals", 0}}
	for _, sp := range specs {
		spec := sp
		cmd := &cobra.Command{Use: spec.name, Short: "Query committed public withdrawal contracts", Args: cobra.ExactArgs(spec.n), RunE: func(cmd *cobra.Command, args []string) error {
			c, e := client.GetClientQueryContext(cmd)
			if e != nil {
				return e
			}
			q := types.NewQueryClient(c)
			var out proto.Message
			switch spec.name {
			case "withdrawal-params":
				out, e = q.WithdrawalParams(cmd.Context(), &types.QueryWithdrawalParamsRequest{})
			case "withdrawal":
				id, err := tssHex(args[0], 32)
				if err != nil {
					return err
				}
				out, e = q.Withdrawal(cmd.Context(), &types.QueryWithdrawalRequest{RequestId: id})
			case "withdrawal-plan":
				id, err := tssHex(args[0], 32)
				if err != nil {
					return err
				}
				rev, err := uintArg(args[1])
				if err != nil {
					return err
				}
				out, e = q.WithdrawalPlan(cmd.Context(), &types.QueryWithdrawalPlanRequest{RequestId: id, Revision: rev})
			case "withdrawal-input":
				h, err := chainhash.NewHashFromStr(args[0])
				if err != nil || len(args[0]) != 64 {
					return fmt.Errorf("invalid display txid")
				}
				v, err := strconv.ParseUint(args[1], 10, 32)
				if err != nil {
					return err
				}
				out, e = q.WithdrawalInput(cmd.Context(), &types.QueryWithdrawalInputRequest{Txid: h[:], Vout: uint32(v)})
			case "withdrawals":
				owner, _ := cmd.Flags().GetString("owner")
				limit, _ := cmd.Flags().GetUint64("limit")
				key, _ := cmd.Flags().GetString("page-key")
				var id []byte
				if key != "" {
					id, e = tssHex(key, 32)
					if e != nil {
						return e
					}
				}
				out, e = q.Withdrawals(cmd.Context(), &types.QueryWithdrawalsRequest{Owner: owner, Limit: limit, PageKey: id})
			}
			if e != nil {
				return e
			}
			return c.PrintProto(out)
		}}
		if spec.name == "withdrawals" {
			cmd.Flags().String("owner", "", "NAXA owner")
			cmd.Flags().Uint64("limit", 20, "Page size, at most 100")
			cmd.Flags().String("page-key", "", "Last request id as hexadecimal")
		}
		flags.AddQueryFlagsToCmd(cmd)
		root.AddCommand(cmd)
	}
}
