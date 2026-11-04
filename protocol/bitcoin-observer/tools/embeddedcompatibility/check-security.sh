#!/usr/bin/env bash
# JSON govulncheck exits successfully even when findings exist: parse findings.
set -euo pipefail
export PATH=/usr/local/go/bin:$PATH
cd "$(dirname "$0")/../.."
: "${GOVULNCHECK_BIN:?set the fixed, independently installed scanner path}"
report=${1:?provide an output log path}
/usr/local/go/bin/go version
"$GOVULNCHECK_BIN" -json ./noderuntime ./registry ./transport ./p2psource/neutrinobackend ./p2psource ./storagebudget > "$report"
jq -e -s '
  any(.[]; .config.scan_level? == "symbol") and
  all(.[]; ((.finding.trace? // []) | all(.function? == null)))
' "$report"
