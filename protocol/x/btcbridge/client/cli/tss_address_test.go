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

func TestTSSAddressCLIGeneratesTypedMessages(t *testing.T) {
	owner := sdk.AccAddress(bytes.Repeat([]byte{4}, 20))
	for _, kind := range []string{"policy", "finalize"} {
		r, e := module.NewInterfaceRegistry(sdk.GetConfig().GetBech32AccountAddrPrefix(), sdk.GetConfig().GetBech32ValidatorAddrPrefix())
		if e != nil {
			t.Fatal(e)
		}
		types.RegisterInterfaces(r)
		cdc := codec.NewProtoCodec(r)
		var out bytes.Buffer
		c := client.Context{}.WithCodec(cdc).WithInterfaceRegistry(r).WithTxConfig(authtx.NewTxConfig(cdc, authtx.DefaultSignModes)).WithFromAddress(owner).WithOutput(&out).WithGenerateOnly(true).WithOffline(true)
		cmd := GetTxCmd()
		cmd.SetContext(context.Background())
		if e = client.SetCmdClientContext(cmd, c); e != nil {
			t.Fatal(e)
		}
		args := []string{"finalize-derived-deposit-address", "1", owner.String()}
		want := "MsgFinalizeDerivedDepositAddress"
		if kind == "policy" {
			args = []string{"configure-tss-address-policy", strings.Repeat("01", 32), strings.Repeat("02", 32), "0", "--enabled"}
			want = "MsgConfigureTSSAddressPolicy"
		}
		args = append(args, "--from", owner.String(), "--generate-only", "--offline", "--account-number", "0", "--sequence", "0")
		cmd.SetArgs(args)
		if e = cmd.Execute(); e != nil {
			t.Fatal(e)
		}
		if !bytes.Contains(out.Bytes(), []byte(want)) {
			t.Fatal(out.String())
		}
	}
	cmd, _, e := GetQueryCmd().Find([]string{"tss-address-policy"})
	if e != nil || cmd.Name() != "tss-address-policy" {
		t.Fatal(e)
	}
}

func TestT02BAddressQuotaFlagRemoved(t *testing.T) {
	cmd, _, e := GetTxCmd().Find([]string{"configure-tss-address-policy"})
	if e != nil {
		t.Fatal(e)
	}
	if cmd.Flags().Lookup("max-allocations") != nil {
		t.Fatal("operator quota flag retained")
	}
	if e = cmd.ParseFlags([]string{"--max-allocations", "4096"}); e == nil || !strings.Contains(e.Error(), "unknown flag") {
		t.Fatal(e)
	}
}
