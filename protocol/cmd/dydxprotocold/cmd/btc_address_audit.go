package cmd

import (
	"context"
	"cosmossdk.io/log"
	"errors"
	"fmt"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/server"
	sdk "github.com/cosmos/cosmos-sdk/types"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"
	dydxapp "github.com/dydxprotocol/v4-chain/protocol/app"
	"github.com/spf13/cobra"
	"io"
	"os"
	"path/filepath"
)

// ExportBTCAddressAuditCmd is an offline, one-shot subcommand, never a daemon.
func ExportBTCAddressAuditCmd() *cobra.Command {
	return exportBTCAuditCmd("export-btc-address-audit", "Export public BTC address rows from a stopped node (not full-chain genesis)", func(app *dydxapp.App, ctx sdk.Context, callCtx context.Context, w io.Writer) error {
		return app.BtcBridgeKeeper.ExportAddressAudit(ctx, callCtx, w)
	})
}

func exportBTCAuditCmd(name, short string, export func(*dydxapp.App, sdk.Context, context.Context, io.Writer) error) *cobra.Command {
	var height int64
	var output string
	cmd := &cobra.Command{Use: name, Short: short, Args: cobra.NoArgs, SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) (err error) {
			defer func() {
				if p := recover(); p != nil {
					err = fmt.Errorf("address audit application load failed: %v", p)
				}
			}()
			if height == 0 || height < -1 {
				return errors.New("height must be -1 or a positive committed height")
			}
			home, e := cmd.Flags().GetString(flags.FlagHome)
			if e != nil {
				return e
			}
			home, e = filepath.Abs(home)
			if e != nil {
				return e
			}
			genesis, e := genutiltypes.AppGenesisFromFile(filepath.Join(home, "config", "genesis.json"))
			if e != nil {
				return e
			}
			if _, e = os.Stat(filepath.Join(home, "data", "application.db")); e != nil {
				return e
			}
			sc := server.GetServerContextFromCmd(cmd)
			sc.Viper.Set(flags.FlagHome, home)
			sc.Viper.Set(flags.FlagChainID, genesis.ChainID)
			for _, name := range []string{"btc-observer-enabled", "btc-withdrawal-broadcast-enabled", "tss-enabled", "tss-signing-enabled", "price-daemon-enabled", "liquidation-daemon-enabled", "bridge-daemon-enabled", "oracle.enabled", "slinky-vote-extension-oracle-enabled"} {
				sc.Viper.Set(name, false)
			}
			backend := server.GetAppDBBackend(sc.Viper)
			if backend != dbm.GoLevelDBBackend {
				return fmt.Errorf("offline address audit requires the current GoLevelDB backend, got %s", backend)
			}
			// Opening the existing DB obtains its exclusive lock; a live node is rejected.
			db, e := dbm.NewDB("application", backend, filepath.Join(home, "data"))
			if e != nil {
				return e
			}
			owned := false
			defer func() {
				if !owned {
					err = errors.Join(err, db.Close())
				}
			}()
			app := dydxapp.New(log.NewNopLogger(), db, nil, true, sc.Viper, baseapp.SetChainID(genesis.ChainID))
			owned = true
			defer func() { err = errors.Join(err, app.Close()) }()
			committedHeight := height
			if committedHeight == -1 {
				committedHeight = app.LastBlockHeight()
			}
			ctx, e := app.CreateQueryContext(committedHeight, false)
			if e != nil {
				return e
			}
			// The pinned SDK reinstalls its check-state header after selecting the
			// historical multistore. Bind the audit metadata explicitly to that view.
			ctx = ctx.WithBlockHeight(committedHeight).WithChainID(genesis.ChainID)
			return publishAddressAudit(cmd.Context(), output, func(w io.Writer) error { return export(app, ctx, cmd.Context(), w) })
		}}
	cmd.Flags().Int64Var(&height, "height", -1, "Committed height (-1 means latest)")
	cmd.Flags().StringVar(&output, "output", "", "New audit filename; existing paths are never overwritten")
	if e := cmd.MarkFlagRequired("output"); e != nil {
		panic(e)
	}
	return cmd
}

type auditOutputFile interface {
	io.Writer
	Sync() error
	Close() error
	Name() string
}
type auditPublicationOps struct {
	create  func(string) (auditOutputFile, error)
	link    func(string, string) error
	syncDir func(string) error
}

func defaultAuditPublicationOps() auditPublicationOps {
	return auditPublicationOps{
		create: func(dir string) (auditOutputFile, error) { return os.CreateTemp(dir, ".btc-address-audit-*") },
		link:   os.Link,
		syncDir: func(path string) error {
			d, e := os.Open(path)
			if e != nil {
				return e
			}
			return errors.Join(d.Sync(), d.Close())
		},
	}
}
func publishAddressAudit(ctx context.Context, target string, export func(io.Writer) error) error {
	return publishAddressAuditWithOps(ctx, target, export, defaultAuditPublicationOps())
}
func publishAddressAuditWithOps(ctx context.Context, target string, export func(io.Writer) error, ops auditPublicationOps) (err error) {
	if target == "" || export == nil {
		return errors.New("output path and exporter required")
	}
	absolute, e := filepath.Abs(target)
	if e != nil {
		return e
	}
	parent := filepath.Dir(absolute)
	resolved, e := filepath.EvalSymlinks(parent)
	if e != nil {
		return e
	}
	if resolved != parent {
		return errors.New("audit output directory must not contain symbolic links")
	}
	if _, e = os.Lstat(absolute); !os.IsNotExist(e) {
		if e == nil {
			return os.ErrExist
		}
		return e
	}
	f, e := ops.create(parent)
	if e != nil {
		return e
	}
	name := f.Name()
	closed := false
	published := false
	defer func() {
		if !closed {
			err = errors.Join(err, f.Close())
		}
		if e := os.Remove(name); e != nil && !os.IsNotExist(e) {
			err = errors.Join(err, fmt.Errorf("audit temporary file cleanup failed (published=%t): %w", published, e))
		}
	}()
	if e = ctx.Err(); e != nil {
		return e
	}
	if e = export(f); e != nil {
		return e
	}
	if e = ctx.Err(); e != nil {
		return e
	}
	if e = f.Sync(); e != nil {
		return e
	}
	e = f.Close()
	closed = true
	if e != nil {
		return e
	}
	if e = ops.link(name, absolute); e != nil {
		return e
	}
	published = true
	if e = ops.syncDir(parent); e != nil {
		return fmt.Errorf("audit published but directory sync unconfirmed: %w", e)
	}
	return nil
}

// The CLI uses the export convention (-1), while SDK queries use zero for latest.
func addressAuditSDKHeight(height int64) int64 {
	if height == -1 {
		return 0
	}
	return height
}
