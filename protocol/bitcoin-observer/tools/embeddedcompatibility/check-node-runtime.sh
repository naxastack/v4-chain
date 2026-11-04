#!/usr/bin/env bash
# Isolated acceptance only. Never a deployment launcher.
set -euo pipefail
root=$(cd "$(dirname "$0")/../../../.." && pwd)
if [[ $# -gt 1 || ( $# -eq 1 && ${1:-} != --preflight-only ) ]]; then
  printf 'usage: %s [--preflight-only]\n' "$0" >&2; exit 2
fi
# Same frozen entry threshold as the D10 fixture, before mktemp/build/start.
minimum_free_bytes=16106127360
available=$(LC_ALL=C df --output=avail -B1 / | tail -1 | tr -d '[:space:]')
printf 'root_free_bytes=%s required_free_bytes=%s\n' "$available" "$minimum_free_bytes"
if [[ ! $available =~ ^[0-9]+$ ]] || [[ $available -lt $minimum_free_bytes ]]; then
  printf 'Root disk below 15 GiB; refusing full-node validation. No cleanup performed.\n' >&2
  exit 78
fi
if [[ ${1:-} == --preflight-only ]]; then
  printf 'Disk entry gate passed only; no build or node test executed.\n'; exit 0
fi
: "${NAXA_CORE_BIN:?explicit regtest Core binary directory required}"
: "${NAXA_P2P_QUOTA_ROOT:?explicit existing bounded filesystem required}"
scratch=$(mktemp -d /tmp/naxa-node-runtime.XXXXXX)
trap 'printf "validation artifacts retained: %s\n" "$scratch"' EXIT
export PATH=/usr/local/go/bin:/usr/bin:/bin
export GOTOOLCHAIN=go1.26.9
go_bin=/usr/local/go/bin/go
cd "$root/protocol"
"$go_bin" version
"$go_bin" build -mod=readonly -p 2 -ldflags=-w -o "$scratch/dydxprotocold" ./cmd/dydxprotocold
export NAXA_NODE_BIN="$scratch/dydxprotocold"
sha256sum "$NAXA_NODE_BIN"
"$go_bin" version -m "$NAXA_NODE_BIN"
"$go_bin" test -mod=readonly -p 2 -v -count=1 -timeout 270s ./daemons/bitcoin
"$go_bin" test -mod=readonly -p 2 -v -count=1 -timeout 240s ./app -run 'BtcBridge|BitcoinObserver'
