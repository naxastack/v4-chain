// Package tss embeds the isolated TSS core in the NAXA node lifecycle.
package tss

import (
	"fmt"
	servertypes "github.com/cosmos/cosmos-sdk/server/types"
	"github.com/dydxprotocol/v4-chain/protocol/lib/nodegenesis"
	"github.com/spf13/cast"
	"github.com/spf13/cobra"
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	Enabled        = "tss-enabled"
	StateDir       = "tss-state-dir"
	NodeID         = "tss-node-id"
	SigningEnabled = "tss-withdrawal-signing-enabled"
)

type Config struct {
	Enabled                  bool
	SigningEnabled           bool
	GenesisID                [32]byte
	Home, Node, ChainID, API string
}

func AddFlags(cmd *cobra.Command) {
	cmd.Flags().Bool(Enabled, false, "Enable embedded isolated TSS ceremonies")
	cmd.Flags().Bool(SigningEnabled, false, "Explicitly enable isolated committed-permit withdrawal signing; never broadcast Bitcoin")
	cmd.Flags().String(StateDir, "", "Existing owned TSS home, separate from consensus keys")
	cmd.Flags().String(NodeID, "", "Public TSS node ID registered in the committee")
}
func ConfigFromOptions(o servertypes.AppOptions, chain string) (c Config, err error) {
	if o.Get(Enabled) == nil {
		return c, nil
	}
	if o.Get(SigningEnabled) != nil {
		c.SigningEnabled, err = cast.ToBoolE(o.Get(SigningEnabled))
		if err != nil {
			return c, err
		}
	}
	c.Enabled, err = cast.ToBoolE(o.Get(Enabled))
	if err != nil || !c.Enabled {
		if c.SigningEnabled && err == nil {
			return c, fmt.Errorf("withdrawal signing requires TSS enabled")
		}
		return c, err
	}
	if c.SigningEnabled {
		home, e := cast.ToStringE(o.Get("home"))
		if e != nil || !filepath.IsAbs(home) {
			return c, fmt.Errorf("signing requires an absolute node home")
		}
		c.GenesisID, e = nodegenesis.HashGenesisFile(filepath.Join(home, "config", "genesis.json"))
		if e != nil {
			return c, e
		}
	}
	c.ChainID = chain
	if c.Home, err = cast.ToStringE(o.Get(StateDir)); err != nil {
		return c, err
	}
	if c.Node, err = cast.ToStringE(o.Get(NodeID)); err != nil {
		return c, err
	}
	if chain == "" || len(chain) > 128 || !filepath.IsAbs(c.Home) || filepath.Clean(c.Home) != c.Home || c.Home == "/" || len(c.Node) == 0 || len(c.Node) > 32 {
		return c, fmt.Errorf("invalid TSS identity/home/chain configuration")
	}
	enabled, e := cast.ToBoolE(o.Get("api.enable"))
	if e != nil || !enabled {
		return c, fmt.Errorf("embedded TSS requires this node's API")
	}
	address, e := cast.ToStringE(o.Get("api.address"))
	if e != nil {
		return c, e
	}
	u, e := url.Parse("http://" + strings.TrimPrefix(address, "tcp://"))
	if e != nil || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return c, fmt.Errorf("invalid TSS local API")
	}
	ip := net.ParseIP(u.Hostname())
	port, e := strconv.Atoi(u.Port())
	if ip == nil || !ip.IsLoopback() || e != nil || port < 1 || port > 65535 {
		return c, fmt.Errorf("TSS API must be numeric loopback")
	}
	c.API = u.String()
	return c, nil
}
