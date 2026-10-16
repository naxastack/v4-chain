#!/usr/bin/env bash
set -euo pipefail
root=/home/peter/naxa-btc-scan-regtest-1
logs=/home/peter/naxastack/naxa-docs/develop/D10/tmp/d10-closeout-20261015
downloads=$root/downloads
fingerprint=152812300785C96444D3334D17565732E08E5E41
expected=07f77afd326639145b9ba9562912b2ad2ccec47b8a305bd075b4f4cb127b7ed7
export GNUPGHOME=$root/gnupg
[[ -d $GNUPGHOME && -d $logs ]] || exit 2
for key in achow101.gpg achow101-independent.gpg; do
  gpg --batch --show-keys --with-colons "$downloads/$key" | grep -Fx "fpr:::::::::$fingerprint:" >/dev/null
done
gpg --batch --import "$downloads/achow101.gpg" > "$logs/key-import.log.txt" 2>&1
set +e
gpg --batch --status-fd 1 --verify "$downloads/SHA256SUMS.asc" "$downloads/SHA256SUMS" > "$logs/core-signatures.log.txt" 2>&1
signature_exit=$?
set -e
printf 'aggregate_gpg_exit=%s (unknown other signers are not accepted as verified)\n' "$signature_exit"
grep -F "[GNUPG:] VALIDSIG $fingerprint " "$logs/core-signatures.log.txt"
if grep -Eq '\[GNUPG:\] (BADSIG|REVKEYSIG|EXPKEYSIG|EXPSIG)' "$logs/core-signatures.log.txt"; then exit 1; fi
archive=$downloads/bitcoin-28.1-x86_64-linux-gnu.tar.gz
[[ $(sha256sum "$archive" | cut -d' ' -f1) == "$expected" ]] || exit 1
grep -Fx "$expected  bitcoin-28.1-x86_64-linux-gnu.tar.gz" "$downloads/SHA256SUMS"
sha256sum "$archive" "$downloads/SHA256SUMS" "$downloads/SHA256SUMS.asc" "$downloads/achow101.gpg"
if [[ ${1:-install} == verify-only ]]; then
  [[ -d $root/bitcoin-28.1 ]] || exit 2
else
  [[ ! -e $root/bitcoin-28.1 ]] || { echo 'Existing installation: refusing overwrite'; exit 2; }
  tar -xzf "$archive" -C "$root"
fi
"$root/bitcoin-28.1/bin/bitcoind" --version | head -4
"$root/bitcoin-28.1/bin/bitcoin-cli" --version
uname -srmo
echo 'Pinned signer, archive digest and runtime versions verified for isolated regtest only.'
