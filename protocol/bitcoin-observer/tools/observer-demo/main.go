// observer-demo is a validation-only executable, never a node deployment service.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/rpc"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/scan"
	p2p "github.com/dydxprotocol/v4-chain/bitcoin-observer/tools/supervisedp2pvalidation"
	"os"
	"strings"
	"time"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "observer:", e)
		os.Exit(1)
	}
}
func run() (retErr error) {
	backend := flag.String("bitcoin-source", "p2p", "p2p (default), or explicit historical rpc comparison")
	helper := flag.String("bitcoin-p2p-source-demo", "", "validation-only source process binary; not a node requirement")
	state := flag.String("p2p-state", "", "dedicated quota tmpfs mount")
	peers := flag.String("bitcoin-peers", "", "comma-separated loopback regtest P2P peers")
	endpoint := flag.String("bitcoin-rpc", "http://127.0.0.1:18443", "isolated loopback Bitcoin RPC")
	cookie := flag.String("cookie", "", "RPC cookie file (never printed)")
	api := flag.String("naxa-api", "", "synchronized local naxa gateway")
	chain := flag.String("chain-id", "", "expected naxa chain ID")
	height := flag.Int64("height", -1, "single block height; no checkpoint is written")
	flag.Parse()
	if *height < 0 || *api == "" || *chain == "" {
		return fmt.Errorf("naxa-api, chain-id and nonnegative height required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var client scan.Source
	switch *backend {
	case "p2p":
		if *helper == "" || *state == "" || *peers == "" || *cookie != "" {
			return errors.New("P2P source demo, quota state and peers required; no RPC fallback")
		}
		source, err := p2p.Open(ctx, p2p.Config{Binary: *helper, StateRoot: *state, Peers: strings.Split(*peers, ",")})
		if err != nil {
			return err
		}
		defer func() { retErr = errors.Join(retErr, source.Close()) }()
		if err := source.WaitHeight(ctx, *height); err != nil {
			return err
		}
		client = source
	case "rpc":
		if *cookie == "" {
			return errors.New("explicit RPC comparison requires cookie")
		}
		secret, e := os.ReadFile(*cookie)
		if e != nil {
			return errors.New("cannot read cookie")
		}
		parts := strings.SplitN(strings.TrimSpace(string(secret)), ":", 2)
		if len(parts) != 2 {
			return errors.New("invalid cookie")
		}
		source, e := rpc.New(*endpoint, parts[0], parts[1])
		if e != nil {
			return e
		}
		client = source
	default:
		return errors.New("unknown Bitcoin source")
	}
	gateway, e := registry.NewGateway(*api)
	if e != nil {
		return e
	}
	index, e := registry.Load(ctx, gateway, *chain)
	if e != nil {
		return e
	}
	if *height == 0 {
		result, e := scan.Read(ctx, client, index, scan.DefaultConfig(), 0, nil)
		if e != nil {
			return e
		}
		return json.NewEncoder(os.Stdout).Encode(result)
	}
	parent, e := client.Hash(ctx, *height-1)
	if e != nil {
		return e
	}
	result, e := scan.Read(ctx, client, index, scan.DefaultConfig(), *height, &parent)
	if e != nil {
		return e
	}
	return json.NewEncoder(os.Stdout).Encode(result)
}
