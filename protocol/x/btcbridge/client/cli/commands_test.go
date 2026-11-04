package cli

import (
	"bytes"
	"context"
	"encoding/hex"
	"testing"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtx "github.com/cosmos/cosmos-sdk/x/auth/tx"
	"github.com/dydxprotocol/v4-chain/protocol/app/module"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
)

func TestCLICommandsAndArgumentBounds(t *testing.T) {
	tx := GetTxCmd()
	cmd, _, e := tx.Find([]string{"submit-headers"})
	if e != nil || cmd.Name() != "submit-headers" {
		t.Fatal("missing tx command")
	}
	if cmd.Args(cmd, nil) == nil || cmd.Args(cmd, make([]string, 129)) == nil {
		t.Fatal("unbounded header arguments")
	}
	for _, name := range []string{"status", "header"} {
		q, _, e := GetQueryCmd().Find([]string{name})
		if e != nil || q.Name() != name {
			t.Fatalf("missing query %s", name)
		}
	}
	value, _ := cmd.Flags().GetString("bitcoin-network")
	if value != "regtest" {
		t.Fatal("wrong network default")
	}
}
func TestCLIUnsignedGenerationUsesCanonicalMessage(t *testing.T) {
	r, e := module.NewInterfaceRegistry(sdk.GetConfig().GetBech32AccountAddrPrefix(), sdk.GetConfig().GetBech32ValidatorAddrPrefix())
	if e != nil {
		t.Fatal(e)
	}
	types.RegisterInterfaces(r)
	cdc := codec.NewProtoCodec(r)
	sender := sdk.AccAddress(bytes.Repeat([]byte{9}, 20))
	var out bytes.Buffer
	ctx := client.Context{}.WithCodec(cdc).WithInterfaceRegistry(r).WithTxConfig(authtx.NewTxConfig(cdc, authtx.DefaultSignModes)).WithFromAddress(sender).WithOutput(&out).WithGenerateOnly(true).WithOffline(true)
	cmd := GetTxCmd()
	cmd.SetContext(context.Background())
	if e := client.SetCmdClientContext(cmd, ctx); e != nil {
		t.Fatal(e)
	}
	cmd.SetArgs([]string{"submit-headers", hex.EncodeToString(make([]byte, 80)), "--from", sender.String(), "--generate-only", "--offline", "--account-number", "0", "--sequence", "0"})
	if e := cmd.Execute(); e != nil {
		t.Fatal(e)
	}
	if !bytes.Contains(out.Bytes(), []byte("/dydxprotocol.btcbridge.MsgSubmitHeaders")) || !bytes.Contains(out.Bytes(), []byte(sender.String())) {
		t.Fatalf("unexpected generated transaction %s", out.String())
	}
}
