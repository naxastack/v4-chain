package cli

import (
	"encoding/hex"
	"fmt"
	"strconv"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/client/tx"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/spf13/cobra"
)

func buildSettlementMessage(sender string, args []string) (*types.MsgSettleWithdrawalPayment, error) {
	if len(args) < 4 || len(args) > 4+evidence.MaxMerkleDepth {
		return nil, fmt.Errorf("expected permit, block hash, index, raw transaction and at most 32 siblings")
	}
	permit, e := tssHex(args[0], 32)
	if e != nil {
		return nil, e
	}
	block, e := bitcoinDisplayHash(args[1])
	if e != nil {
		return nil, e
	}
	index, e := strconv.ParseUint(args[2], 10, 32)
	if e != nil {
		return nil, e
	}
	if len(args[3]) == 0 || len(args[3]) > 16384 {
		return nil, fmt.Errorf("raw transaction must be 1..8192 bytes of hex")
	}
	raw, e := hex.DecodeString(args[3])
	if e != nil {
		return nil, e
	}
	m := &types.MsgSettleWithdrawalPayment{Sender: sender, PermitId: permit, BlockHash: block, TxIndex: uint32(index), RawTx: raw}
	for _, arg := range args[4:] {
		sibling, e := bitcoinDisplayHash(arg)
		if e != nil {
			return nil, e
		}
		m.MerkleSiblings = append(m.MerkleSiblings, sibling)
	}
	return m, m.ValidateBasic()
}
func addSettlementTx(root *cobra.Command) {
	cmd := &cobra.Command{Use: "submit-withdrawal-payment [permit-id] [block-display-hash] [tx-index] [raw-tx-hex] [sibling-display-hash]...", Short: "Prove one signed withdrawal; short confirmation records inclusion and does not burn", Args: cobra.RangeArgs(4, 36), RunE: func(cmd *cobra.Command, args []string) error {
		c, e := client.GetClientTxContext(cmd)
		if e != nil {
			return e
		}
		msg, e := buildSettlementMessage(c.GetFromAddress().String(), args)
		if e != nil {
			return e
		}
		return tx.GenerateOrBroadcastTxCLI(c, cmd.Flags(), msg)
	}}
	flags.AddTxFlagsToCmd(cmd)
	root.AddCommand(cmd)
}
func addSettlementQuery(root *cobra.Command) {
	cmd := &cobra.Command{Use: "withdrawal-settlement [permit-id]", Short: "Query the derived payment phase; this does not write state", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		c, e := client.GetClientQueryContext(cmd)
		if e != nil {
			return e
		}
		id, e := tssHex(args[0], 32)
		if e != nil {
			return e
		}
		out, e := types.NewQueryClient(c).WithdrawalSettlement(cmd.Context(), &types.QueryWithdrawalSettlementRequest{PermitId: id})
		if e != nil {
			return e
		}
		return c.PrintProto(out)
	}}
	flags.AddQueryFlagsToCmd(cmd)
	root.AddCommand(cmd)
}
