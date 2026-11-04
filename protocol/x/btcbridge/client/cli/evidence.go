package cli

import (
	"encoding/hex"
	"fmt"
	"strconv"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/client/tx"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/evidence"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/spf13/cobra"
)

func bitcoinDisplayHash(s string) ([]byte, error) {
	if len(s) != 64 {
		return nil, fmt.Errorf("Bitcoin display hash must have 64 hex characters")
	}
	h, e := chainhash.NewHashFromStr(s)
	if e != nil {
		return nil, e
	}
	return h[:], nil
}
func buildEvidenceMessage(sender, network string, rule uint32, args []string) (*types.MsgSubmitTxEvidence, error) {
	if len(args) < 3 || len(args) > 3+evidence.MaxMerkleDepth {
		return nil, fmt.Errorf("expected block hash, index, raw transaction and at most 32 siblings")
	}
	hash, e := bitcoinDisplayHash(args[0])
	if e != nil {
		return nil, e
	}
	index, e := strconv.ParseUint(args[1], 10, 32)
	if e != nil {
		return nil, e
	}
	if len(args[2]) < 20 || len(args[2]) > 2*evidence.MaxRawTxBytes {
		return nil, fmt.Errorf("raw transaction must be bounded wire hex")
	}
	raw, e := hex.DecodeString(args[2])
	if e != nil {
		return nil, e
	}
	cfg := types.EvidenceConfig()
	m := &types.MsgSubmitTxEvidence{Sender: sender, Network: network, RuleVersion: rule, BitcoinGenesis: cfg.Genesis[:], BlockHash: hash, TxIndex: uint32(index), RawTx: raw}
	for _, arg := range args[3:] {
		hash, e := bitcoinDisplayHash(arg)
		if e != nil {
			return nil, e
		}
		m.MerkleSiblings = append(m.MerkleSiblings, hash)
	}
	return m, m.ValidateBasic()
}
func addEvidenceTx(root *cobra.Command) {
	cmd := &cobra.Command{Use: "submit-tx-evidence [block-display-hash] [tx-index] [raw-tx-hex] [sibling-display-hash]...", Short: "Store a confirmed regtest inclusion candidate; does not credit or issue assets", Args: cobra.RangeArgs(3, 35), RunE: func(cmd *cobra.Command, args []string) error {
		c, e := client.GetClientTxContext(cmd)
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
		msg, e := buildEvidenceMessage(c.GetFromAddress().String(), network, rule, args)
		if e != nil {
			return e
		}
		return tx.GenerateOrBroadcastTxCLI(c, cmd.Flags(), msg)
	}}
	cmd.Flags().String("bitcoin-network", "regtest", "Frozen Bitcoin network")
	cmd.Flags().Uint32("rule-version", 1, "Frozen Bitcoin validation rule")
	flags.AddTxFlagsToCmd(cmd)
	root.AddCommand(cmd)
}
func addEvidenceQuery(root *cobra.Command) {
	cmd := &cobra.Command{Use: "tx-evidence [block-display-hash] [tx-index] [txid-display-hash]", Short: "Query one stored inclusion candidate and its current canonical/confirmation state", Args: cobra.ExactArgs(3), RunE: func(cmd *cobra.Command, args []string) error {
		block, e := bitcoinDisplayHash(args[0])
		if e != nil {
			return e
		}
		index, e := strconv.ParseUint(args[1], 10, 32)
		if e != nil {
			return e
		}
		id, e := bitcoinDisplayHash(args[2])
		if e != nil {
			return e
		}
		network, e := cmd.Flags().GetString("bitcoin-network")
		if e != nil {
			return e
		}
		if network != "regtest" {
			return fmt.Errorf("isolated regtest only")
		}
		c, e := client.GetClientQueryContext(cmd)
		if e != nil {
			return e
		}
		cfg := types.EvidenceConfig()
		out, e := types.NewQueryClient(c).TxEvidence(cmd.Context(), &types.QueryTxEvidenceRequest{Network: network, Ref: &types.TxEvidenceRef{BitcoinGenesis: cfg.Genesis[:], BlockHash: block, TxIndex: uint32(index), Txid: id}})
		if e != nil {
			return e
		}
		return c.PrintProto(out)
	}}
	cmd.Flags().String("bitcoin-network", "regtest", "Frozen Bitcoin network")
	flags.AddQueryFlagsToCmd(cmd)
	root.AddCommand(cmd)
}
