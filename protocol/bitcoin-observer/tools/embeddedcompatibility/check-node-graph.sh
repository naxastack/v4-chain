#!/usr/bin/env bash
# Validation only: overlay the node's exact replace rules without changing it.
set -euo pipefail
root=$(cd "$(dirname "$0")/../../../.." && pwd)
cd "$root/protocol"
scratch=$(mktemp -d)
trap 'printf "overlay retained for inspection: %s\n" "$scratch"' EXIT
cp go.mod "$scratch/node.mod"
cp go.sum "$scratch/node.sum"
go_bin=/usr/local/go/bin/go
"$go_bin" mod edit -modfile="$scratch/node.mod" -go=1.23.6 \
  -require=github.com/dydxprotocol/v4-chain/bitcoin-observer@v0.0.0 \
  -replace=github.com/dydxprotocol/v4-chain/bitcoin-observer=./bitcoin-observer
"$go_bin" mod edit -modfile="$scratch/node.mod" \
  -replace=github.com/lightninglabs/neutrino=./bitcoin-observer/third_party/neutrino
# Main-module replacements, not replacements from dependency modules, govern.
"$go_bin" list -mod=mod -modfile="$scratch/node.mod" -m all
selected=$("$go_bin" list -mod=mod -modfile="$scratch/node.mod" -m -f '{{.Dir}}' github.com/lightninglabs/neutrino)
test "$selected" = "$root/protocol/bitcoin-observer/third_party/neutrino"
"$go_bin" test -mod=mod -modfile="$scratch/node.mod" -count=1 \
  github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource \
  github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource/neutrinobackend \
  github.com/dydxprotocol/v4-chain/protocol/bitcoin/...
"$go_bin" build -p 2 -ldflags=-w -mod=mod -modfile="$scratch/node.mod" \
  -o "$scratch/dydxprotocold-validation" ./cmd/dydxprotocold
"$go_bin" build -p 2 -ldflags=-w -mod=mod -modfile="$scratch/node.mod" \
  -o "$scratch/node-btc-link" \
  "$root/protocol/bitcoin-observer/tools/embeddedcompatibility/node_link_probe.go"
"$scratch/node-btc-link"
