# In-process Neutrino backend

Explicit regtest-only implementation of `p2psource.Backend`. It synchronizes
headers and returns complete blocks. It does not match deposit addresses, mint,
sign, manage keys or start another process. dydxprotocold binding is D12-T01-C,
not completed by this package's independent tests.

The library is the naxa-owned public-v0.17.1 adaptation under
`../../third_party/neutrino`; see UPSTREAM.md, source hashes and the baseline
import commit there. Never replace to, link or execute the read-only
`naxastack/neutrino` reference checkout. The btcd prerelease and existing btcec
replacement are explicit in the parent module; SDK dependencies are not upgraded.

The caller supplies a lifetime Context, one or two literal loopback peers and
absolute QuotaRoot/StateDir paths (StateDir is a direct child). QuotaRoot must
already be backed by a kernel-limited filesystem of at most 1 GiB, with at least
16 MiB free. No mount/sudo/cgroup is performed. Ordinary directory size is not a
quota; project-quota APIs are not implemented. Existing cache genesis is checked
before opening the database; wrong/truncated cache is rejected without erasure.

Requests run synchronously. Cancellation stops the whole BTC service, closes
owned connections and joins requests/dials. Close waits, explicitly releases
header files, then closes its DB. Reopen requires a new backend after Close.
The implementation does not change upstream connection globals. Cumulative
network bytes, active connections, caches and history are bounded; kernel
capacity and a health watcher protect storage. Watcher timing is NOT a hard
quota. Disk accounting does not provide per-package memory/OOM isolation.

The quota-backed tmpfs used by tests is not a production persistence design or
T02 crash/reboot acceptance. This regtest envelope is not mainnet/real-funds
approval. Fully validating scripts/UTXOs and naxa issuance are not its purpose.

`Status.Ready` is a local, conservative readiness sample. It combines upstream
IsCurrent with a connected, version-known, verack-complete sync peer through
the owned NaxaSyncReady patch. Upstream can consider no sync peer current; that
alone is not enough for heartbeat production. No peer query/subscription or
background goroutine was added. This is not authenticated naxa health, global
Bitcoin consensus, qualified coverage or an unspent proof. Recheck at submission.
The new readiness guard has unit/owned-source-integrity evidence only; live
peer/reorg/cancellation acceptance must be rerun, not inherited from T01.

## Independent validation (Ubuntu)

```bash
cd /home/peter/naxastack/v4-chain/protocol/bitcoin-observer
env GOTOOLCHAIN=go1.26.9 GOPROXY=off \
  NAXA_BTC_QUOTA_ROOT=/home/peter/naxa-btc-p2p-helper-state \
  NAXA_CORE_BIN=/home/peter/naxa-btc-scan-regtest-1/bitcoin-28.1/bin \
  /usr/local/go/bin/go test -mod=readonly -race -v -count=1 \
  -timeout=180s ./p2psource/neutrinobackend
# Explicit exclusive-volume fill probe; refuses unrelated data and removes
# only its own files. Do not run concurrently with other users of this volume.
env GOTOOLCHAIN=go1.26.9 GOPROXY=off NAXA_BTC_ENOSPC_PROBE=1 \
  NAXA_BTC_QUOTA_ROOT=/home/peter/naxa-btc-p2p-helper-state \
  /usr/local/go/bin/go test -mod=readonly -race -v -count=1 \
  -run TestKernelFilesystemFullStopsSource -timeout=60s ./p2psource/neutrinobackend
```

Missing external fixture configuration is SKIP, never acceptance. Tests cover
strict FD release, partial-constructor rollback, wrong cache without mutation,
actual cancellation/reopen, semantic P2P corruption, complete witness bytes,
heavier forks and new data after primary-peer exit. Port/history parsing tests
remain independent. Toolchain, scan findings and final node graph/build are
separate evidence; see develop/D12 task records.
