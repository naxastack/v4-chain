// Package bitcoin supplies node configuration, not consensus state or workers.
package bitcoin

import (
	"fmt"
	"strings"

	servertypes "github.com/cosmos/cosmos-sdk/server/types"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/noderuntime"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/spf13/cast"
	"github.com/spf13/cobra"
)

const (
	RegistryMaxRows  = "btc-observer-registry-max-rows"
	RegistryMaxBytes = "btc-observer-registry-max-bytes"
	Enabled          = "btc-observer-enabled"
	StateDir         = "btc-observer-state-dir"
	QuotaRoot        = "btc-observer-quota-root"
	Peers            = "btc-observer-peers"
	Height           = "btc-observer-height"
	Account          = "btc-observer-account"
)

func AddFlags(cmd *cobra.Command) {
	cmd.Flags().StringSlice(WithdrawalBroadcastPeers, nil, "One or two numeric loopback regtest peers for signed payment broadcast")
	cmd.Flags().String(WithdrawalBroadcastStateDir, "", "Private payment journal directory, separate from Bitcoin scanning state")
	l := registry.DefaultRegistryLimits()
	cmd.Flags().Uint64(RegistryMaxRows, l.MaxRows, "Local registry DB row budget, not an address allocation quota")
	cmd.Flags().Uint64(RegistryMaxBytes, l.MaxBytes, "Local registry DB byte budget, not consensus state")
	cmd.Flags().Bool(Enabled, false, "Enable embedded regtest observation inside this node (no signing or issuance)")
	cmd.Flags().Bool(WithdrawalBroadcastEnabled, false, "Submit already-signed withdrawal transactions from this node. Default off; a lost response does not change consensus")
	cmd.Flags().String(StateDir, "", "Dedicated direct child of the kernel-limited quota root")
	cmd.Flags().String(QuotaRoot, "", "Existing kernel-limited filesystem root, at most 1 GiB")
	cmd.Flags().StringSlice(Peers, nil, "One or two numeric loopback regtest Bitcoin P2P peers")
	cmd.Flags().Int64(Height, -1, "-1: durable continuous mode; 0..4096: legacy single-block diagnostic only")
	cmd.Flags().String(Account, "", "Public observer account for continuous local candidate/outbox ownership; no signing authority")
}

// ConfigFromOptions fails closed instead of silently accepting malformed flags.
// The endpoint is the node's own configured API, not an arbitrary state server.
func ConfigFromOptions(o servertypes.AppOptions, chain string) (c noderuntime.Config, err error) {
	if o.Get(Enabled) == nil {
		return c, nil
	}
	c.Enabled, err = cast.ToBoolE(o.Get(Enabled))
	if err != nil {
		return c, err
	}
	if !c.Enabled {
		return c, nil
	}
	c.ChainID = chain
	api, e := cast.ToBoolE(o.Get("api.enable"))
	if e != nil || !api {
		return c, fmt.Errorf("BTC observation requires the local node API enabled")
	}
	addr, e := cast.ToStringE(o.Get("api.address"))
	if e != nil {
		return c, e
	}
	c.API = "http://" + strings.TrimPrefix(addr, "tcp://")
	if c.StateDir, err = cast.ToStringE(o.Get(StateDir)); err != nil {
		return c, err
	}
	if c.QuotaRoot, err = cast.ToStringE(o.Get(QuotaRoot)); err != nil {
		return c, err
	}
	if c.Peers, err = cast.ToStringSliceE(o.Get(Peers)); err != nil {
		return c, err
	}
	c.Height = -1
	if o.Get(Account) != nil {
		if c.Account, err = cast.ToStringE(o.Get(Account)); err != nil {
			return c, err
		}
	}
	if o.Get(Height) != nil {
		if c.Height, err = cast.ToInt64E(o.Get(Height)); err != nil {
			return c, err
		}
	}
	c.RegistryLimits = registry.DefaultRegistryLimits()
	if o.Get(RegistryMaxRows) != nil {
		if c.RegistryLimits.MaxRows, err = cast.ToUint64E(o.Get(RegistryMaxRows)); err != nil {
			return c, err
		}
	}
	if o.Get(RegistryMaxBytes) != nil {
		if c.RegistryLimits.MaxBytes, err = cast.ToUint64E(o.Get(RegistryMaxBytes)); err != nil {
			return c, err
		}
	}
	return c, c.Validate()
}
