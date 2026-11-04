//go:build ignore

// Explicit-file compilation only; not a deployment program or default module
// dependency. check-node-graph.sh builds it against protocol's actual graph.
package main

import (
	"fmt"

	probe "github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource/neutrinobackend"
	"github.com/dydxprotocol/v4-chain/protocol/app"
)

func main() {
	_, err := probe.NewNeutrinoBackend(probe.NeutrinoConfig{})
	if err == nil {
		panic("invalid probe configuration accepted")
	}
	fmt.Printf("node app %T and real BTC adapter linked; no services started\n", (*app.App)(nil))
}
