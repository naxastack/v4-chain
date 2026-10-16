#!/usr/bin/env bash
set -u -o pipefail

if [[ $# != 1 ]]; then
  echo 'usage: bash verify.sh ABSOLUTE_NEW_LOG_DIRECTORY' >&2
  exit 2
fi
case "$1" in /*) ;; *) echo 'absolute log directory required' >&2; exit 2 ;; esac
if [[ -e "$1" ]]; then
  echo 'log directory must not already exist' >&2
  exit 2
fi
mkdir -p -- "$1" || exit 2
log_dir=$1
cd -- "$(dirname -- "$0")" || exit 2
export GOPROXY=off GOMAXPROCS=2 GOFLAGS=-mod=readonly
go_bin=/usr/local/go/bin/go
result=0

run() {
  local name=$1
  shift
  printf '%q' "$1" >> "$log_dir/commands.txt"
  local argument
  for argument in "${@:2}"; do
    printf ' %q' "$argument" >> "$log_dir/commands.txt"
  done
  printf '\n' >> "$log_dir/commands.txt"
  "$@" > "$log_dir/$name.log.txt" 2>&1
  local status=$?
  printf '%s\n' "$status" > "$log_dir/$name.exit.txt"
  printf '%s exit=%s\n' "$name" "$status"
  if [[ $status != 0 ]]; then result=1; fi
}

run toolchain "$go_bin" version
run directed timeout 120s "$go_bin" test -mod=readonly -count=1 -json ./...
run race timeout 180s "$go_bin" test -mod=readonly -race -count=1 -json ./...
run vet timeout 120s "$go_bin" vet -mod=readonly ./...
run verify timeout 30s "$go_bin" mod verify
run imports timeout 30s "$go_bin" list -mod=readonly -deps -test ./...
run graph timeout 30s "$go_bin" list -m -mod=readonly all
run module-hashes sha256sum go.mod go.sum
exit "$result"
