package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/client/tx"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/spf13/cobra"
)

const maxDepositJSON = 4 << 20

type depositBundle struct {
	Version uint32                      `json:"version"`
	Network string                      `json:"network"`
	Proofs  []types.MsgSubmitTxEvidence `json:"proofs"`
	Credits []types.MsgCreditDeposit    `json:"credits"`
}

func decodeDepositJSON(r io.Reader, out any) error {
	raw, e := io.ReadAll(io.LimitReader(r, maxDepositJSON+1))
	if e != nil {
		return e
	}
	if len(raw) > maxDepositJSON {
		return fmt.Errorf("deposit JSON exceeds 4 MiB")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e = d.Decode(out); e != nil {
		return e
	}
	if d.Decode(new(any)) != io.EOF {
		return fmt.Errorf("trailing deposit JSON")
	}
	return nil
}
func buildDepositMessages(r io.Reader, sender string) ([]sdk.Msg, error) {
	var b depositBundle
	if e := decodeDepositJSON(r, &b); e != nil {
		return nil, e
	}
	if b.Version != 1 || b.Network != "regtest" || len(b.Proofs) > 32 || len(b.Credits) == 0 || len(b.Credits) > 64 {
		return nil, fmt.Errorf("bounded version 1 regtest deposit bundle required")
	}
	var out []sdk.Msg
	var rawBytes uint64
	for i := range b.Proofs {
		m := b.Proofs[i]
		m.Sender = sender
		if e := m.ValidateBasic(); e != nil {
			return nil, e
		}
		rawBytes += uint64(len(m.RawTx))
		out = append(out, &m)
	}
	if rawBytes > 1<<20 {
		return nil, fmt.Errorf("proof raw bytes exceed 1 MiB")
	}
	for i := range b.Credits {
		m := b.Credits[i]
		m.Sender = sender
		if e := m.ValidateBasic(); e != nil {
			return nil, e
		}
		out = append(out, &m)
	}
	return out, types.ValidateCreditMessageOrder(out)
}
func addIssuanceTx(root *cobra.Command) {
	bundle := &cobra.Command{Use: "deposit-btc [bundle.json]", Short: "Submit all proofs then credits in one signed regtest SDK transaction (JSON bytes use base64)", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		ctx, e := client.GetClientTxContext(cmd)
		if e != nil {
			return e
		}
		f, e := os.Open(args[0])
		if e != nil {
			return e
		}
		defer f.Close()
		msgs, e := buildDepositMessages(f, ctx.GetFromAddress().String())
		if e != nil {
			return e
		}
		return tx.GenerateOrBroadcastTxCLI(ctx, cmd.Flags(), msgs...)
	}}
	credit := &cobra.Command{Use: "credit-deposit [request.json]", Short: "Credit a stored output to its permanent registered owner; amount is never caller-selected", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		ctx, e := client.GetClientTxContext(cmd)
		if e != nil {
			return e
		}
		f, e := os.Open(args[0])
		if e != nil {
			return e
		}
		defer f.Close()
		var m types.MsgCreditDeposit
		if e = decodeDepositJSON(f, &m); e != nil {
			return e
		}
		m.Sender = ctx.GetFromAddress().String()
		if e = m.ValidateBasic(); e != nil {
			return e
		}
		return tx.GenerateOrBroadcastTxCLI(ctx, cmd.Flags(), &m)
	}}
	flags.AddTxFlagsToCmd(bundle)
	flags.AddTxFlagsToCmd(credit)
	root.AddCommand(bundle, credit)
}
func addIssuanceQueries(root *cobra.Command) {
	summary := &cobra.Command{Use: "reserve-summary", Short: "Query book reserves, not independent Bitcoin UTXO observations", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		ctx, e := client.GetClientQueryContext(cmd)
		if e != nil {
			return e
		}
		out, e := types.NewQueryClient(ctx).ReserveSummary(cmd.Context(), &types.QueryReserveSummaryRequest{})
		if e != nil {
			return e
		}
		return ctx.PrintProto(out)
	}}
	flags.AddQueryFlagsToCmd(summary)
	root.AddCommand(summary)
	for _, kind := range []string{"credit", "source"} {
		kind := kind
		cmd := &cobra.Command{Use: kind + " [txid-display-hash] [vout]", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
			if len(args[0]) != 64 {
				return fmt.Errorf("exact Bitcoin display hash required")
			}
			id, e := chainhash.NewHashFromStr(args[0])
			if e != nil {
				return e
			}
			v, e := strconv.ParseUint(args[1], 10, 32)
			if e != nil {
				return e
			}
			ctx, e := client.GetClientQueryContext(cmd)
			if e != nil {
				return e
			}
			g := types.EvidenceConfig().Genesis
			req := &types.QueryCreditRequest{BitcoinGenesis: g[:], Txid: id[:], Vout: uint32(v)}
			client := types.NewQueryClient(ctx)
			if kind == "credit" {
				out, e := client.Credit(cmd.Context(), req)
				if e != nil {
					return e
				}
				return ctx.PrintProto(out)
			}
			out, e := client.Source(cmd.Context(), &types.QuerySourceRequest{BitcoinGenesis: req.BitcoinGenesis, Txid: req.Txid, Vout: req.Vout})
			if e != nil {
				return e
			}
			return ctx.PrintProto(out)
		}}
		flags.AddQueryFlagsToCmd(cmd)
		root.AddCommand(cmd)
	}
	classify := &cobra.Command{Use: "classify-deposit [request.json]", Short: "Preview classification without minting or proving unspentness", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		f, e := os.Open(args[0])
		if e != nil {
			return e
		}
		defer f.Close()
		var req types.QueryDepositClassificationRequest
		if e = decodeDepositJSON(f, &req); e != nil {
			return e
		}
		ctx, e := client.GetClientQueryContext(cmd)
		if e != nil {
			return e
		}
		out, e := types.NewQueryClient(ctx).DepositClassification(cmd.Context(), &req)
		if e != nil {
			return e
		}
		return ctx.PrintProto(out)
	}}
	flags.AddQueryFlagsToCmd(classify)
	root.AddCommand(classify)
	journal := &cobra.Command{Use: "journal [after-id] [limit]", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		after, e := strconv.ParseUint(args[0], 10, 64)
		if e != nil {
			return e
		}
		limit, e := strconv.ParseUint(args[1], 10, 32)
		if e != nil || limit > 100 {
			return fmt.Errorf("journal limit must be at most 100")
		}
		ctx, e := client.GetClientQueryContext(cmd)
		if e != nil {
			return e
		}
		out, e := types.NewQueryClient(ctx).Journal(cmd.Context(), &types.QueryJournalRequest{AfterId: after, Limit: uint32(limit)})
		if e != nil {
			return e
		}
		return ctx.PrintProto(out)
	}}
	flags.AddQueryFlagsToCmd(journal)
	root.AddCommand(journal)
}
