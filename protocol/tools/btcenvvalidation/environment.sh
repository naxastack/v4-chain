#!/usr/bin/env bash
set -eo pipefail
# Isolated D10 fixture lifecycle. No reset/delete or broad process matching.
root=/home/peter/naxa-btc-scan-regtest-1
chain_id=naxa-btc-scan-regtest-1
repo=$(cd "$(dirname "$0")/../../.." && pwd)
bin=$root/dydxprotocold
core=$root/bitcoin-28.1/bin
export PATH=/usr/local/go/bin:/home/peter/go/bin:$PATH
names=(alice bob carl dave)
btc() { "$core/bitcoin-cli" -regtest -datadir="$root/bitcoin" -rpcport=18443 "$@"; }
check_space() {
  [[ $(df --output=avail -B1 "$root" | tail -1) -ge 16106127360 ]] || { echo 'Less than 15 GiB available'; exit 1; }
}
ports_free() {
  local port
  for port in 18443 18444 28656 28657 28756 28757 28856 28857 28956 28957 29090 29190 29290 29390 29091 29191 29291 29391 28117 28217 28317 28417; do
    [[ ${1:-all} == naxa && $port == 1844[34] ]] && continue
    if ss -H -ltn "sport = :$port" | grep -q .; then echo "Port occupied: $port"; exit 1; fi
  done
}
core_start() {
  "$core/bitcoind" -regtest -datadir="$root/bitcoin" -server=1 -daemonwait=1 \
    -connect=0 -listen=0 -dnsseed=0 -discover=0 -upnp=0 -natpmp=0 -listenonion=0 \
    -rpcbind=127.0.0.1 -rpcallowip=127.0.0.1 -rpcport=18443 -port=18444 \
    -prune=0 -txindex=1 -fallbackfee=0.00001 -debuglogfile=debug.log
  [[ $(btc getblockchaininfo | jq -r .chain) == regtest ]] || exit 1
}
core_init() {
  [[ ! -e $root/bitcoin ]] || { echo 'Bitcoin directory exists; refusing reinitialization'; exit 2; }
  mkdir -m 700 "$root/bitcoin"
  core_start
  btc createwallet d10-fixture > /dev/null
  for name in alice bob internal; do
    address=$(btc -rpcwallet=d10-fixture getnewaddress "$name" bech32)
    btc -rpcwallet=d10-fixture getaddressinfo "$address" | jq --arg name "$name" '{name:$name,address,scriptPubKey,iswitness,ismine}' > "$root/public/$name-bitcoin.json"
  done
  btc getblockhash 0 > "$root/public/bitcoin-genesis.txt"
  btc -rpcwallet=d10-fixture generatetoaddress 105 "$(jq -r .address "$root/public/internal-bitcoin.json")" > "$root/public/initial-blocks.json"
  btc getblockchaininfo > "$root/public/bitcoin-info.json"
}
fork_test() {
  [[ ! -e $root/public/fork-summary.json ]] || { echo 'Fork fixture already exists'; exit 2; }
  local address anchor oldfirst oldtip altfirst alttip finaltip
  address=$(jq -r .address "$root/public/internal-bitcoin.json")
  if [[ ! -s $root/public/branch-a.json ]]; then
    btc -rpcwallet=d10-fixture generatetoaddress 3 "$address" > "$root/public/branch-a.json"
  fi
  oldfirst=$(jq -r '.[0]' "$root/public/branch-a.json")
  oldtip=$(jq -r '.[-1]' "$root/public/branch-a.json")
  anchor=$(btc getblockheader "$oldfirst" | jq -r .previousblockhash)
  btc reconsiderblock "$oldfirst"
  btc invalidateblock "$oldfirst"
  # A different coinbase script prevents reproducing an invalidated block.
  address=$(jq -r .address "$root/public/bob-bitcoin.json")
  btc -rpcwallet=d10-fixture generatetoaddress 2 "$address" > "$root/public/branch-b.json"
  altfirst=$(jq -r '.[0]' "$root/public/branch-b.json")
  alttip=$(btc getbestblockhash)
  btc reconsiderblock "$oldfirst"
  [[ $(btc getbestblockhash) == "$oldtip" ]] || { echo 'Higher-work branch A not selected'; exit 1; }
  btc invalidateblock "$oldfirst"
  btc -rpcwallet=d10-fixture generatetoaddress 3 "$address" > "$root/public/branch-b-extension.json"
  finaltip=$(btc getbestblockhash)
  btc reconsiderblock "$oldfirst"
  [[ $(btc getbestblockhash) == "$finaltip" ]] || { echo 'Higher-work extended branch B not selected'; exit 1; }
  btc getchaintips > "$root/public/chain-tips.json"
  for hash in "$anchor" "$oldtip" "$alttip" "$finaltip"; do
    btc getblockheader "$hash" > "$root/public/header-$hash.json"
    btc getblockheader "$hash" false > "$root/public/header-$hash.hex"
  done
  jq -n --arg anchor "$anchor" --arg oldtip "$oldtip" --arg alttip "$alttip" --arg finaltip "$finaltip" \
    '{anchor:$anchor,branch_a:$oldtip,branch_b_short:$alttip,branch_b_final:$finaltip,shorter_loses:true,extended_wins:true}' > "$root/public/fork-summary.json"
}
naxa_init() {
  [[ -x $bin ]] || exit 2
  accounts=()
  if [[ ${1:-fresh} != resume ]]; then
  [[ ! -e $root/naxa ]] || { echo 'Naxa directory exists; use explicit naxa-resume'; exit 2; }
  mkdir -m 700 "$root/naxa" "$root/private"
  for name in "${names[@]}"; do
    home=$root/naxa/$name
    "$bin" init "$name" --chain-id "$chain_id" --home "$home" > "$root/private/$name-init.log" 2>&1
    "$bin" keys add "$name" --keyring-backend test --home "$home" --output json > "$root/private/$name-key.json" 2>&1
    chmod 600 "$root/private/$name-key.json"
    accounts+=("$("$bin" keys show "$name" -a --keyring-backend test --home "$home")")
    "$bin" keys show "$name" --keyring-backend test --home "$home" --output json > "$root/public/$name-account.json"
  done
  else
    [[ -s $root/naxa/genesis-stage.json ]] || { echo 'No completed base-genesis checkpoint'; exit 2; }
    if find "$root/naxa" -type d -name '*.db' -print -quit | grep -q .; then
      echo 'Refusing genesis resume after application/consensus databases exist'; exit 2
    fi
    for name in "${names[@]}"; do
      accounts+=("$("$bin" keys show "$name" -a --keyring-backend test --home "$root/naxa/$name")")
    done
  fi
  source "$repo/protocol/testing/genesis.sh"
  genesis=$root/naxa/alice/config/genesis.json
  if [[ ${1:-fresh} != resume ]]; then
  edit_genesis "$root/naxa/alice/config" "${accounts[*]}" '' '' '' \
    "$repo/protocol/daemons/pricefeed/client/constants/testdata" "$repo/protocol/testing/delaymsg_config" '' ''
  update_genesis_use_test_volatile_market "$root/naxa/alice/config"
  # Base genesis only: finite test gas and byte ceilings, no BTC bridge state.
  jq '.consensus.params.block.max_gas="80000000" | .consensus.params.block.max_bytes="4194304"' "$genesis" > "$root/naxa/genesis-stage.json"
  fi
  cp "$root/naxa/genesis-stage.json" "$genesis"
  jq -e '[.app_state.assets.assets[] | select(.id==2 or .denom=="naxabtc-regtest")] | length==0' "$genesis" > /dev/null
  for i in 0 1 2 3; do
    name=${names[$i]}; home=$root/naxa/$name
    [[ $name == alice ]] || cp "$genesis" "$home/config/genesis.json"
    for account in "${accounts[@]}"; do
      if ! jq -e --arg account "$account" '.app_state.auth.accounts[] | select((.address // .base_account.address)==$account)' "$home/config/genesis.json" > /dev/null; then
        "$bin" add-genesis-account "$account" "100000000000000000$USDC_DENOM,$TESTNET_VALIDATOR_NATIVE_TOKEN_BALANCE$NATIVE_TOKEN" --home "$home"
      fi
    done
    if ! compgen -G "$home/config/gentx/*.json" > /dev/null; then
      "$bin" gentx "$name" "1000000000000000000$NATIVE_TOKEN" --moniker "$name" --keyring-backend test --chain-id "$chain_id" --home "$home" > "$root/private/$name-gentx.log" 2>&1
    fi
  done
  for name in bob carl dave; do cp "$root/naxa/$name/config/gentx/"*.json "$root/naxa/alice/config/gentx/"; done
  "$bin" collect-gentxs --home "$root/naxa/alice" > "$root/private/collect.log" 2>&1
  jq -e '[.app_state.genutil.gen_txs[].body.messages[] | select(."@type"=="/cosmos.staking.v1beta1.MsgCreateValidator") | .value.amount] | length==4 and all(.=="1000000000000000000")' "$root/naxa/alice/config/genesis.json" >/dev/null || { echo 'Unexpected validator stake; refusing fixture startup'; exit 1; }
  peers=''
  for i in 0 1 2 3; do
    name=${names[$i]}; id=$("$bin" tendermint show-node-id --home "$root/naxa/$name")
    peers+="${peers:+,}$id@127.0.0.1:$((28656+i*100))"
  done
  for i in 0 1 2 3; do
    name=${names[$i]}; home=$root/naxa/$name
    [[ $name == alice ]] || cp "$root/naxa/alice/config/genesis.json" "$home/config/genesis.json"
    cfg=$home/config/config.toml; app=$home/config/app.toml
    dasel put -t string -f "$cfg" rpc.laddr -v "tcp://127.0.0.1:$((28657+i*100))"
    dasel put -t string -f "$cfg" p2p.laddr -v "tcp://127.0.0.1:$((28656+i*100))"
    dasel put -t string -f "$cfg" p2p.persistent_peers -v "$peers"
    dasel put -t bool -f "$cfg" p2p.pex -v false
    dasel put -t bool -f "$cfg" p2p.addr_book_strict -v false
    dasel put -t bool -f "$cfg" p2p.allow_duplicate_ip -v true
    dasel put -t string -f "$cfg" consensus.timeout_commit -v '2s'
    dasel put -t int -f "$cfg" mempool.max_tx_bytes -v 1048576
    dasel put -t string -f "$app" grpc.address -v "127.0.0.1:$((29090+i*100))"
    dasel put -t string -f "$app" grpc-web.address -v "127.0.0.1:$((29091+i*100))"
    dasel put -t string -f "$app" api.address -v "tcp://127.0.0.1:$((28117+i*100))"
    dasel put -t bool -f "$app" api.enable -v true
    dasel put -t bool -f "$app" oracle.enabled -v false
    dasel put -t bool -f "$app" oracle.metrics_enabled -v false
  done
  cp "$root/naxa/alice/config/genesis.json" "$root/public/naxa-base-genesis.json"
  sha256sum "$root/naxa/"*/config/genesis.json > "$root/public/genesis-hashes.txt"
}
naxa_start() {
  for name in "${names[@]}"; do
    home=$root/naxa/$name
    [[ -d $home ]] || exit 2
    if [[ -f $home/process.pid ]] && kill -0 "$(cat "$home/process.pid")" 2>/dev/null; then echo 'Existing live process'; exit 2; fi
    nohup "$bin" start --home "$home" --log_level info --bridge-daemon-enabled=false \
      --price-daemon-enabled=false --liquidation-daemon-enabled=false \
      --unix-socket-address "$home/daemons.sock" --max-daemon-unhealthy-seconds 4294967295 >> "$home/run.log" 2>&1 &
    echo $! > "$home/process.pid"
  done
}
naxa_stop() {
  for name in "${names[@]}"; do
    home=$root/naxa/$name; [[ -f $home/process.pid ]] || continue
    pid=$(cat "$home/process.pid")
    if kill -0 "$pid" 2>/dev/null; then
      [[ $(readlink -f "/proc/$pid/exe") == "$bin" ]] || { echo 'PID identity mismatch'; exit 1; }
      tr '\0' '\n' < "/proc/$pid/cmdline" | grep -Fx "$home" >/dev/null || exit 1
      kill -TERM "$pid"
    fi
  done
}
case ${1:-} in
  core-init) check_space; ports_free; mkdir -p "$root/public"; core_init ;;
  fork-test) fork_test ;;
  core-start) core_start ;;
  core-stop) btc stop ;;
  naxa-init) check_space; naxa_init ;;
  naxa-resume) check_space; naxa_init resume ;;
  naxa-start) check_space; ports_free naxa; naxa_start ;;
  naxa-stop) naxa_stop ;;
  *) echo 'usage: environment.sh core-init|fork-test|core-start|core-stop|naxa-init|naxa-resume|naxa-start|naxa-stop'; exit 2 ;;
esac
