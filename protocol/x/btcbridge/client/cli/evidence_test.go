package cli

import (
	"bytes"
	"context"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtx "github.com/cosmos/cosmos-sdk/x/auth/tx"
	"github.com/dydxprotocol/v4-chain/protocol/app/module"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func TestEvidenceCLIBoundsAndHashOrder(t *testing.T) {
	sender := sdk.AccAddress(bytes.Repeat([]byte{9}, 20)).String()
	block := chainhash.Hash{1, 2, 3}
	args := []string{block.String(), "0", hex.EncodeToString(make([]byte, 10))}
	m, e := buildEvidenceMessage(sender, "regtest", 1, args)
	if e != nil || !bytes.Equal(m.BlockHash, block[:]) {
		t.Fatal(m, e)
	}
	for _, kind := range []string{"hash", "index", "raw", "depth", "hex", "network"} {
		t.Run(kind, func(t *testing.T) {
			a := append([]string(nil), args...)
			network := "regtest"
			switch kind {
			case "hash":
				a[0] = "00"
			case "index":
				a[1] = "4294967296"
			case "raw":
				a[2] = strings.Repeat("00", 100*1024+1)
			case "depth":
				a = append(a, make([]string, 33)...)
			case "hex":
				a[2] = strings.Repeat("z", 20)
			case "network":
				network = "mainnet"
			}
			if _, e := buildEvidenceMessage(sender, network, 1, a); e == nil {
				t.Fatal("invalid CLI input accepted")
			}
		})
	}
	for _, root := range []struct {
		tx   bool
		name string
	}{{true, "submit-tx-evidence"}, {false, "tx-evidence"}} {
		cmd := GetQueryCmd()
		if root.tx {
			cmd = GetTxCmd()
		}
		found, _, e := cmd.Find([]string{root.name})
		if e != nil || found.Name() != root.name {
			t.Fatal(e)
		}
		if found.Args(found, nil) == nil {
			t.Fatal("missing evidence args accepted")
		}
	}
}

func TestEvidenceCLIUnsignedCanonicalMessage(t *testing.T) {
	r, e := module.NewInterfaceRegistry(sdk.GetConfig().GetBech32AccountAddrPrefix(), sdk.GetConfig().GetBech32ValidatorAddrPrefix())
	if e != nil {
		t.Fatal(e)
	}
	types.RegisterInterfaces(r)
	cdc := codec.NewProtoCodec(r)
	config := authtx.NewTxConfig(cdc, authtx.DefaultSignModes)
	sender := sdk.AccAddress(bytes.Repeat([]byte{9}, 20))
	var output bytes.Buffer
	ctx := client.Context{}.WithCodec(cdc).WithInterfaceRegistry(r).WithTxConfig(config).WithFromAddress(sender).WithOutput(&output).WithGenerateOnly(true).WithOffline(true)
	cmd := GetTxCmd()
	cmd.SetContext(context.Background())
	if e = client.SetCmdClientContext(cmd, ctx); e != nil {
		t.Fatal(e)
	}
	block := chainhash.Hash{5, 6}
	cmd.SetArgs([]string{"submit-tx-evidence", block.String(), "0", hex.EncodeToString(make([]byte, 10)), "--from", sender.String(), "--generate-only", "--offline", "--account-number", "0", "--sequence", "0"})
	if e = cmd.Execute(); e != nil {
		t.Fatal(e)
	}
	tx, e := config.TxJSONDecoder()(output.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	msgs := tx.GetMsgs()
	if len(msgs) != 1 {
		t.Fatal("wrong message count")
	}
	m, ok := msgs[0].(*types.MsgSubmitTxEvidence)
	if !ok || m.Sender != sender.String() || !bytes.Equal(m.BlockHash, block[:]) {
		t.Fatal(msgs)
	}
}
