package cli

import (
	"fmt"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	regwire "github.com/dydxprotocol/v4-chain/protocol/bitcoin/registry/registrywire"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/spf13/cobra"
	"io"
	"os"
	"strconv"
)

func readRegistryV2Reference(path string, c client.Context) (regwire.RegistrySnapshotRefV2, error) {
	var envelope types.QueryRegistryManifestV2Response
	f, e := os.Open(path)
	if e != nil {
		return envelope.Snapshot, e
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, 16385))
	if e != nil {
		return envelope.Snapshot, e
	}
	if len(data) > 16384 {
		return envelope.Snapshot, fmt.Errorf("v2 manifest file exceeds 16 KiB")
	}
	if e = c.Codec.UnmarshalJSON(data, &envelope); e != nil {
		return envelope.Snapshot, e
	}
	return envelope.Snapshot, regwire.ValidateSnapshot(envelope.Snapshot)
}
func addRegistryV2Queries(root *cobra.Command) {
	manifest := &cobra.Command{Use: "registry-manifest-v2", Short: "Read the committed v2 registry reference; save JSON for fixed-height pages", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		c, e := client.GetClientQueryContext(cmd)
		if e != nil {
			return e
		}
		out, e := types.NewQueryClient(c).RegistryManifestV2(cmd.Context(), &types.QueryRegistryManifestV2Request{})
		if e != nil {
			return e
		}
		return c.PrintProto(out)
	}}
	revisions := &cobra.Command{Use: "registry-revisions-v2 [manifest-json-file] [after-revision]", Short: "Read a bounded revision page at the exact manifest SDK height", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		c, e := client.GetClientQueryContext(cmd)
		if e != nil {
			return e
		}
		ref, e := readRegistryV2Reference(args[0], c)
		if e != nil {
			return e
		}
		after, e := strconv.ParseUint(args[1], 10, 64)
		if e != nil {
			return e
		}
		limit, _ := cmd.Flags().GetUint32("limit")
		if limit < 1 || limit > 128 || after > ref.State.Revision {
			return fmt.Errorf("invalid revision cursor or page limit")
		}
		if c.Height != 0 && uint64(c.Height) != ref.NaxaHeight {
			return fmt.Errorf("--height differs from manifest height")
		}
		c = c.WithHeight(int64(ref.NaxaHeight))
		out, e := types.NewQueryClient(c).RegistryRevisionsV2(cmd.Context(), &types.QueryRegistryRevisionsV2Request{Snapshot: &ref, AfterRevision: after, Limit: limit})
		if e != nil {
			return e
		}
		return c.PrintProto(out)
	}}
	revisions.Flags().Uint32("limit", 128, "Maximum events (1..128), additionally bounded to 256 KiB")
	for _, cmd := range []*cobra.Command{manifest, revisions} {
		flags.AddQueryFlagsToCmd(cmd)
		root.AddCommand(cmd)
	}
}
