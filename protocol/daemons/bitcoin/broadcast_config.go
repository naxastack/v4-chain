package bitcoin

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/btcsuite/btcd/chaincfg"
	servertypes "github.com/cosmos/cosmos-sdk/server/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/broadcast"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/broadcast/p2p"
	"github.com/dydxprotocol/v4-chain/protocol/lib/nodegenesis"
	"github.com/spf13/cast"
)

const WithdrawalBroadcastPeers = "btc-withdrawal-broadcast-peers"
const WithdrawalBroadcastStateDir = "btc-withdrawal-broadcast-state-dir"

type BroadcastConfig struct {
	Enabled  bool
	StateDir string
	Peers    []string
	Domain   broadcast.Domain
}

func BroadcastConfigFromOptions(o servertypes.AppOptions, chain string) (c BroadcastConfig, err error) {
	if o.Get(WithdrawalBroadcastEnabled) == nil {
		return c, nil
	}
	c.Enabled, err = cast.ToBoolE(o.Get(WithdrawalBroadcastEnabled))
	if err != nil || !c.Enabled {
		return c, err
	}
	if chain == "" || len(chain) > 128 {
		return c, fmt.Errorf("broadcast requires a bounded chain ID")
	}
	home, e := cast.ToStringE(o.Get("home"))
	if e != nil || !filepath.IsAbs(home) || filepath.Clean(home) != home {
		return c, fmt.Errorf("broadcast requires an absolute node home")
	}
	path := filepath.Join(home, "config", "genesis.json")
	st, e := os.Lstat(path)
	if e != nil {
		return c, e
	}
	if !st.Mode().IsRegular() || st.Size() > 128<<20 {
		return c, fmt.Errorf("broadcast genesis must be a regular file within 128 MiB")
	}
	c.Domain.ChainID = chain
	c.Domain.BitcoinGenesis = *chaincfg.RegressionNetParams.GenesisHash
	c.Domain.NaxaGenesis, e = nodegenesis.HashGenesisFile(path)
	if e != nil {
		return c, e
	}
	if c.StateDir, err = cast.ToStringE(o.Get(WithdrawalBroadcastStateDir)); err != nil {
		return c, err
	}
	if c.StateDir == "" {
		c.StateDir = filepath.Join(home, "btc-withdrawal-broadcast")
	}
	if !filepath.IsAbs(c.StateDir) || filepath.Clean(c.StateDir) != c.StateDir || c.StateDir == "/" {
		return c, fmt.Errorf("broadcast requires an absolute private state directory")
	}
	if c.StateDir == home || c.StateDir == cast.ToString(o.Get(StateDir)) || c.StateDir == cast.ToString(o.Get("tss-state-dir")) {
		return c, fmt.Errorf("broadcast state must be separate from node, scanner and TSS state")
	}
	if c.Peers, err = cast.ToStringSliceE(o.Get(WithdrawalBroadcastPeers)); err != nil {
		return c, err
	}
	// Constructor performs pure address/network validation and allocates no socket.
	sender, e := p2p.NewSender(c.Peers, &chaincfg.RegressionNetParams)
	if e != nil {
		return c, e
	}
	_ = sender.Close(context.Background())
	return c, nil
}
