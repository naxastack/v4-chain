package cli_test

import (
	"bytes"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/dydxprotocol/v4-chain/protocol/app"
	"github.com/dydxprotocol/v4-chain/protocol/testutil/constants"
	sendingcli "github.com/dydxprotocol/v4-chain/protocol/x/sending/client/cli"
	"github.com/dydxprotocol/v4-chain/protocol/x/sending/types"
	"testing"
)

func TestWithdrawalCLIAssetSelection(t *testing.T) {
	for _, test := range []struct {
		name  string
		flag  []string
		asset uint32
	}{
		{"default-usdc", nil, 0}, {"btc", []string{"--asset-id", "2"}, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			enc := app.GetEncodingConfig()
			var output bytes.Buffer
			ctx := client.Context{}.WithCodec(enc.Codec).WithInterfaceRegistry(enc.InterfaceRegistry).WithTxConfig(enc.TxConfig).WithOutput(&output).WithGenerateOnly(true).WithChainID("test")
			cmd := sendingcli.CmdWithdrawFromSubaccount()
			cmd.SetOut(&output)
			cmd.SetErr(&output)
			if e := client.SetCmdClientContext(cmd, ctx); e != nil {
				t.Fatal(e)
			}
			args := []string{constants.AliceAccAddress.String(), "1", constants.BobAccAddress.String(), "4000", "--generate-only"}
			cmd.SetArgs(append(args, test.flag...))
			if e := cmd.Execute(); e != nil {
				t.Fatalf("generate withdrawal: %v %s", e, output.Bytes())
			}
			tx, e := enc.TxConfig.TxJSONDecoder()(output.Bytes())
			if e != nil {
				t.Fatal(e)
			}
			if len(tx.GetMsgs()) != 1 {
				t.Fatal("one withdrawal required")
			}
			msg, ok := tx.GetMsgs()[0].(*types.MsgWithdrawFromSubaccount)
			if !ok || msg.AssetId != test.asset || msg.Quantums != 4000 || msg.Sender.Number != 1 || msg.Recipient != constants.BobAccAddress.String() {
				t.Fatalf("wrong withdrawal message %+v", msg)
			}
		})
	}
}
