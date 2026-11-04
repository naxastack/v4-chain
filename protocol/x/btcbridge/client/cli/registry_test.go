package cli

import (
	"bytes"
	"context"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtx "github.com/cosmos/cosmos-sdk/x/auth/tx"
	"github.com/dydxprotocol/v4-chain/protocol/app/module"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"strings"
	"testing"
)

func TestRegistryCLIGeneratesBothMessages(t *testing.T) {
	for _, finalize := range []bool{false, true} {
		r, e := module.NewInterfaceRegistry(sdk.GetConfig().GetBech32AccountAddrPrefix(), sdk.GetConfig().GetBech32ValidatorAddrPrefix())
		if e != nil {
			t.Fatal(e)
		}
		types.RegisterInterfaces(r)
		cdc := codec.NewProtoCodec(r)
		owner := sdk.AccAddress(bytes.Repeat([]byte{4}, 20))
		var out bytes.Buffer
		c := client.Context{}.WithCodec(cdc).WithInterfaceRegistry(r).WithTxConfig(authtx.NewTxConfig(cdc, authtx.DefaultSignModes)).WithFromAddress(owner).WithOutput(&out).WithGenerateOnly(true).WithOffline(true)
		cmd := GetTxCmd()
		cmd.SetContext(context.Background())
		if e = client.SetCmdClientContext(cmd, c); e != nil {
			t.Fatal(e)
		}
		args := []string{"request-deposit-address"}
		want := "MsgRequestDepositAddress"
		if finalize {
			args = []string{"finalize-deposit-address", "1", owner.String(), "0014" + strings.Repeat("01", 20), "test-root", "fixed-path", "test-proof", "1"}
			want = "MsgFinalizeDepositAddress"
		}
		args = append(args, "--from", owner.String(), "--generate-only", "--offline", "--account-number", "0", "--sequence", "0")
		cmd.SetArgs(args)
		if e = cmd.Execute(); e != nil {
			t.Fatal(e)
		}
		if !bytes.Contains(out.Bytes(), []byte(want)) {
			t.Fatal("wrong message", out.String())
		}
	}
	for _, name := range []string{"deposit-address", "lookup-script"} {
		cmd, _, e := GetQueryCmd().Find([]string{name})
		if e != nil || cmd.Name() != name || cmd.Args(cmd, nil) == nil {
			t.Fatal("query argument guard", name, e)
		}
	}
}
