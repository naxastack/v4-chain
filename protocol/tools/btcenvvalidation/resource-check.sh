#!/usr/bin/env bash
set -euo pipefail
root=/home/peter/naxa-btc-scan-regtest-1
available=$(df --output=avail -B1 "$root" | tail -1)
used=$(du -s -B1 "$root" | cut -f1)
logs=$(find "$root/naxa" "$root/bitcoin" -type f -name '*.log*' -printf '%s\n' | awk '{s+=$1}END{printf "%.0f",s}')
printf 'available_bytes=%s runtime_bytes=%s log_bytes=%s\n' "$available" "$used" "$logs"
[[ $available -ge 10737418240 && $used -lt 5100273664 && $logs -lt 1073741824 ]] || { echo 'Pause: resource budget exceeded'; exit 1; }
if [[ $used -ge 4294967296 ]]; then echo 'Warning: runtime budget >=80%'; fi
echo 'Resource snapshot within configured test ceilings; not a continuous monitor.'
