package cli

import (
	"fmt"
	"strconv"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/x/btcbridge/types"
	"github.com/spf13/cobra"
)

func readSnapshotRef(cmd *cobra.Command, c client.Context) (*types.RegistrySnapshotRef, error) {
	raw, _ := cmd.Flags().GetString("snapshot-ref")
	if raw == "" {
		return nil, nil
	}
	if len(raw) > 4096 {
		return nil, fmt.Errorf("snapshot reference exceeds 4096 bytes")
	}
	var ref types.RegistrySnapshotRef
	if e := c.Codec.UnmarshalJSON([]byte(raw), &ref); e != nil {
		return nil, e
	}
	if c.Height == 0 || uint64(c.Height) != ref.NaxaHeight {
		return nil, fmt.Errorf("--height must match snapshot_ref.naxa_height")
	}
	return &ref, nil
}
func addSnapshotQueries(root *cobra.Command) {
	for _, changes := range []bool{false, true} {
		isChanges := changes
		use := "registry-snapshot"
		if isChanges {
			use = "registry-changes [after-version] [to-version]"
		}
		argsCheck := cobra.NoArgs
		if isChanges {
			argsCheck = cobra.ExactArgs(2)
		}
		cmd := &cobra.Command{Use: use, Short: "Read a fixed committed registry view; pin --height and --snapshot-ref on subsequent pages", Args: argsCheck, RunE: func(cmd *cobra.Command, args []string) error {
			c, e := client.GetClientQueryContext(cmd)
			if e != nil {
				return e
			}
			ref, e := readSnapshotRef(cmd, c)
			if e != nil {
				return e
			}
			p, e := client.ReadPageRequest(cmd.Flags())
			if e != nil {
				return e
			}
			if p.Offset != 0 || p.Reverse || p.CountTotal || p.Limit > 50 || len(p.Key) > 1024 || len(p.Key) > 0 && ref == nil {
				return fmt.Errorf("use limit 1..50 and a snapshot reference with page-key; offset/reverse/count-total unsupported")
			}
			q := types.NewQueryClient(c)
			var out proto.Message
			if isChanges {
				after, e := strconv.ParseUint(args[0], 10, 64)
				if e != nil {
					return e
				}
				to, e := strconv.ParseUint(args[1], 10, 64)
				if e != nil {
					return e
				}
				if after > to && to != 0 {
					return fmt.Errorf("after-version exceeds to-version")
				}
				out, e = q.RegistryChanges(cmd.Context(), &types.QueryRegistryChangesRequest{Snapshot: ref, AfterVersion: after, ToVersion: to, Pagination: p})
				if e != nil {
					return e
				}
			} else {
				out, e = q.RegistrySnapshot(cmd.Context(), &types.QueryRegistrySnapshotRequest{Snapshot: ref, Pagination: p})
				if e != nil {
					return e
				}
			}
			return c.PrintProto(out)
		}}
		flags.AddQueryFlagsToCmd(cmd)
		flags.AddPaginationFlagsToCmd(cmd, "registry")
		_ = cmd.Flags().Set(flags.FlagLimit, "25")
		cmd.Flags().Lookup(flags.FlagLimit).DefValue = "25"
		cmd.Flags().String("snapshot-ref", "", "Exact response snapshot object as JSON; requires matching --height")
		root.AddCommand(cmd)
	}
}
