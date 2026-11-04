package cli

import (
	"bytes"
	"context"
	"testing"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/codec"
	cdctypes "github.com/cosmos/cosmos-sdk/codec/types"
)

func TestSnapshotCLIRejectsMixedViewBeforeRPC(t *testing.T) {
	for _, args := range [][]string{{"registry-snapshot", "--limit", "51"}, {"registry-snapshot", "--offset", "1"}, {"registry-snapshot", "--page-key", "YQ=="}, {"registry-snapshot", "--snapshot-ref", "{}"}, {"registry-changes", "3", "2"}, {"lookup-script", "00140101010101010101010101010101010101010101", "--snapshot-ref", "{}"}} {
		root := GetQueryCmd()
		var output bytes.Buffer
		c := client.Context{}.WithCodec(codec.NewProtoCodec(cdctypes.NewInterfaceRegistry())).WithOutput(&output)
		root.SetContext(context.Background())
		if e := client.SetCmdClientContext(root, c); e != nil {
			t.Fatal(e)
		}
		root.SetArgs(args)
		if e := root.Execute(); e == nil {
			t.Fatal("bad request accepted", args)
		}
	}
	for _, name := range []string{"registry-snapshot", "registry-changes"} {
		cmd, _, e := GetQueryCmd().Find([]string{name})
		if e != nil || cmd.Name() != name {
			t.Fatal(e)
		}
		limit, _ := cmd.Flags().GetUint64("limit")
		if limit != 25 {
			t.Fatal("wrong bounded default", limit)
		}
	}
}
