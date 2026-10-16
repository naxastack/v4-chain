#!/usr/bin/env bash
set -euo pipefail
# Run in the isolated module. Network output is data, never executable code.
mkdir -p testdata/mainnet-retarget
for height in 30240 $(seq 32245 32256); do
  hash=$(curl --proto '=https' --tlsv1.2 --fail --silent --show-error --connect-timeout 5 --max-time 20 "https://blockstream.info/api/block-height/$height")
  [[ "$hash" =~ ^[0-9a-f]{64}$ ]] || exit 1
  curl --proto '=https' --tlsv1.2 --fail --silent --show-error --connect-timeout 5 --max-time 20 "https://blockstream.info/api/block/$hash/header" -o "testdata/mainnet-retarget/$height.hex"
  printf '%s %s\n' "$height" "$hash"
done
sha256sum testdata/mainnet-retarget/*.hex
