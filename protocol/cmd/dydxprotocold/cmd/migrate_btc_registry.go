package cmd

import (
	"encoding/json"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/noderuntime"
	"github.com/spf13/cobra"
)

// MigrateBTCRegistryStateCmd is an offline subcommand of the existing node
// binary. It never opens a chain database, keyring or network transport.
func MigrateBTCRegistryStateCmd() *cobra.Command {
	var options noderuntime.MigrationOptions
	command := &cobra.Command{Use: "migrate-btc-registry-state", Short: "Check or migrate a stopped observer DB without changing chain state", Args: cobra.NoArgs, SilenceUsage: true,
		PersistentPreRunE: func(*cobra.Command, []string) error { return nil },
		RunE: func(cmd *cobra.Command, args []string) error {
			report, e := noderuntime.MigrateRegistryState(cmd.Context(), options)
			if report.Source != "" {
				encoder := json.NewEncoder(cmd.OutOrStdout())
				encoder.SetIndent("", "  ")
				if outputErr := encoder.Encode(report); outputErr != nil {
					return outputErr
				}
			}
			return e
		},
	}
	flags := command.Flags()
	flags.StringVar(&options.SourceDir, "source-dir", "", "Original observer database directory, not P2P or TSS storage")
	flags.StringVar(&options.TargetDir, "target-dir", "", "Empty target or matching unfinished migration database")
	flags.StringVar(&options.QuotaRoot, "quota-root", "", "Existing common kernel-limited filesystem root, at most 1 GiB")
	flags.StringVar(&options.ChainID, "chain-id", "", "Exact original NAXA chain ID")
	flags.StringVar(&options.Account, "observer-account", "", "Exact original public observer account")
	flags.BoolVar(&options.Check, "check", false, "Audit source and reserve incomplete target; copy no business records")
	flags.BoolVar(&options.Apply, "apply", false, "Copy/resume, verify and atomically bind the completed target")
	for _, name := range []string{"source-dir", "target-dir", "quota-root", "chain-id", "observer-account"} {
		if e := command.MarkFlagRequired(name); e != nil {
			panic(e)
		}
	}
	return command
}
