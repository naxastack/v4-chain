#!/usr/bin/env bash
set -euo pipefail
root=/home/peter/naxa-btc-scan-regtest-1
scripts=$(cd "$(dirname "$0")" && pwd)
out=/home/peter/naxastack/naxa-docs/develop/D10/tmp/d10-closeout-20261015
bash "$scripts/check-naxa.sh" before-restart 5
old_height=$(jq -r .result.sync_info.latest_block_height "$out/before-restart-node0.json.txt")
old_hash=$(jq -r .result.block_id.hash "$out/before-restart-block0.json.txt")
sha256sum "$root/naxa/"*/config/genesis.json > "$out/genesis-before-restart.txt"
bash "$scripts/environment.sh" naxa-stop
for attempt in $(seq 1 30); do
  live=0
  for name in alice bob carl dave; do
    pid=$(cat "$root/naxa/$name/process.pid")
    [[ -e /proc/$pid/exe ]] && live=1
  done
  [[ $live == 0 ]] && break
  sleep 1
done
[[ $live == 0 ]] || { echo 'Nodes failed to stop'; exit 1; }
bash "$scripts/environment.sh" naxa-start
bash "$scripts/check-naxa.sh" after-restart "$((old_height+2))"
for i in 0 1 2 3; do
  curl --fail --silent --max-time 3 "http://127.0.0.1:$((28657+i*100))/block?height=$old_height" > "$out/restored-old-block$i.json.txt"
  [[ $(jq -r .result.block_id.hash "$out/restored-old-block$i.json.txt") == "$old_hash" ]] || exit 1
done
sha256sum "$root/naxa/"*/config/genesis.json > "$out/genesis-after-restart.txt"
diff "$out/genesis-before-restart.txt" "$out/genesis-after-restart.txt"
curl --fail --silent --max-time 3 'http://127.0.0.1:28117/cosmos/bank/v1beta1/supply/by_denom?denom=naxabtc-regtest' > "$out/btc-supply.json.txt"
jq -e '.amount.denom=="naxabtc-regtest" and .amount.amount=="0"' "$out/btc-supply.json.txt" > /dev/null
echo "Restart preserved height $old_height block $old_hash; genesis unchanged; BTC supply zero."
