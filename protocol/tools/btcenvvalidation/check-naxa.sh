#!/usr/bin/env bash
set -euo pipefail
[[ $# == 2 && $1 =~ ^[a-z0-9-]+$ && $2 =~ ^[0-9]+$ ]] || exit 2
tag=$1
minimum=$2
out=/home/peter/naxastack/naxa-docs/develop/D10/tmp/d10-closeout-20261015
for i in 0 1 2 3; do
  port=$((28657+i*100))
  passed=0
  for attempt in $(seq 1 45); do
    if curl --fail --silent --max-time 2 "http://127.0.0.1:$port/status" -o "$out/$tag-node$i.json.txt"; then
      if jq -e --argjson h "$minimum" '.result.node_info.network=="naxa-btc-scan-regtest-1" and (.result.sync_info.latest_block_height|tonumber)>=$h' "$out/$tag-node$i.json.txt" > /dev/null; then passed=1; break; fi
    fi
    sleep 1
  done
  [[ $passed == 1 ]] || { echo "Node $i did not reach $minimum"; exit 1; }
  curl --fail --silent --max-time 3 "http://127.0.0.1:$port/validators" > "$out/$tag-validators$i.json.txt"
  jq -e '[.result.validators[].voting_power] | length==4 and (unique|length)==1' "$out/$tag-validators$i.json.txt" > /dev/null
  jq -r '[.result.node_info.network,.result.sync_info.latest_block_height,.result.sync_info.latest_app_hash] | @tsv' "$out/$tag-node$i.json.txt"
done
# Compare the same committed height on every node, not each node's moving tip.
height=$(jq -r .result.sync_info.latest_block_height "$out/$tag-node0.json.txt")
for i in 0 1 2 3; do
  port=$((28657+i*100))
  curl --fail --silent --max-time 3 "http://127.0.0.1:$port/block?height=$height" > "$out/$tag-block$i.json.txt"
done
[[ $(jq -r '.result.block_id.hash' "$out/$tag-block"*.json.txt | sort -u | wc -l) == 1 ]] || { echo 'Block disagreement'; exit 1; }
curl --fail --silent --max-time 3 "http://127.0.0.1:28657/consensus_params" > "$out/$tag-consensus.json.txt"
jq -e '.result.consensus_params.block.max_gas=="80000000" and .result.consensus_params.block.max_bytes=="4194304"' "$out/$tag-consensus.json.txt" > /dev/null
echo "All four equal-weight nodes agree at height $height; finite gas/byte limits confirmed."
