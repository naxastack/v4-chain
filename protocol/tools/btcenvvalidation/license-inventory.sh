#!/usr/bin/env bash
set -euo pipefail
[[ $# == 1 && $1 == /* && ! -e $1 ]] || { echo 'usage: bash license-inventory.sh NEW_ABSOLUTE_LOG_DIR' >&2; exit 2; }
output=$1
mkdir -p "$output"
root=$(cd "$(dirname "$0")/../../.." && pwd)
export GOPROXY=off GOFLAGS=-mod=readonly GOMAXPROCS=2
go_bin=/usr/local/go/bin/go
for module in btcinputvalidation btcstoragevalidation btcprimitivesvalidation; do
  cd "$root/protocol/tools/$module"
  mkdir -p "$output/$module"
  "$go_bin" list -deps -test -json ./... | jq -s '[.[] | .Module? | select(.Path != null) | (.Replace // .)] | unique_by(.Path)' > "$output/$module/modules.json.txt"
  "$go_bin" list -m -json all > "$output/$module/graph.json.txt"
  "$go_bin" mod verify > "$output/$module/verify.log.txt"
  sha256sum go.mod go.sum > "$output/$module/module-hashes.txt"
  while IFS=$'\t' read -r name version directory; do
    [[ "$name" == github.com/dydxprotocol/v4-chain/protocol/tools/* ]] && continue
    [[ -d "$directory" ]] || { echo "Missing module: $name" >&2; exit 1; }
    key=$(printf '%s' "$name@$version" | tr '/:' '__')
    mkdir -p "$output/$module/licenses/$key"
    count=0
    while IFS= read -r -d '' notice; do
      cp -- "$notice" "$output/$module/licenses/$key/"
      sha256sum "$notice" >> "$output/$module/license-hashes.txt"
      count=$((count+1))
    done < <(find "$directory" -maxdepth 1 -type f \( -iname 'license*' -o -iname 'copying*' -o -iname 'notice*' -o -iname 'patents*' \) -print0)
    printf '%s\t%s\t%s\n' "$name" "$version" "$count" >> "$output/$module/inventory.tsv.txt"
    [[ $count -gt 0 ]] || { echo "Missing notice: $name" >&2; exit 1; }
  done < <(jq -r '.[] | [.Path,(.Version // "local"),.Dir] | @tsv' "$output/$module/modules.json.txt")
done
cp "$(/usr/local/go/bin/go env GOROOT)/LICENSE" "$output/GO-LICENSE.txt"
echo 'Actual imported module notice inventory complete; not an independent legal audit.'
