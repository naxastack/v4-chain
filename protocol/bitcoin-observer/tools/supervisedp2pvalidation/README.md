# Historical process-isolated P2P validation

This is a validation-only tool, not the node architecture. Its source process is
named `bitcoin-p2p-source-demo` under `source-process-demo`. Deployed nodes must
run only `dydxprotocold`, with BTC packages embedded in the same process.
The cgroup/tmpfs/IPC tests below are historical reference evidence, not acceptance
of the new architecture. Do not import this tools package in production.
The in-process library boundary is `../../p2psource`; real backend and node
integration remain subject to dependency/cancellation admission.

This Linux-only Source runs the fixed Neutrino helper in an owned transient
systemd user service. It does not link Neutrino into the observer or naxa app.
The nested `source-process-demo` module retains its own Go and checksum-verified dependency
graph. Its remote module replacement pins commit
`46b0845266c40a4fb6474f6979a6eaa2ca3d0871`; removing it selects an older module
through MVS. The upstream reference checkout must remain read-only.

Admission requires a dedicated, user-owned, mode-0700 tmpfs mount of at most
1GiB, with nosuid/nodev/noexec. An exclusive mount lock prevents concurrent
owners. The helper runs outside the noexec state mount, without group/other
write permission. State is reconstructible local headers/filters/cache only,
not durable business evidence or a T02 checkpoint. A host reboot loses it.

The service enforces MemoryMax=512MiB, no swap, TasksMax=64, a 15-minute maximum
lifetime and group-wide stop. Requests are single-flight (busy fails, no hidden
queue), have a 30-second deadline, bounded JSON frames and 4,000,000-byte raw
blocks. Cancellation stops only the owned service; shutdown has bounded waits.
Unreaped owners retain their exclusive lock, and must not be silently restarted.
Only one or two explicit loopback peers on regtest are allowed; no DNS,
unconfigured dial or Bitcoin RPC fallback exists. The helper exposes only
status/hash/block, never signing or transaction publication.

`WaitHeight` distinguishes block-header and CF-header transport watermarks.
Neither is D11 acceptance or qualified scan coverage. Full witness blocks are
downloaded and decoded by the existing scanner; filters never skip blocks.

History is an in-memory complete genesis prefix, bounded to 4096 heights and
65536 transaction positions for isolated regtest. It uses the existing complete
decoder and rechecks canonical hashes. Multiple historical positions are
retained; missing or ambiguous txids fail closed. `LocateBefore` receives spend
context; legacy context-free `Locate` deliberately fails. Reorg detection stops
and requires reopening/rebuilding; durable backfill/recovery remains T02.

```sh
cd /home/peter/naxastack/v4-chain/protocol/bitcoin-observer/tools/supervisedp2pvalidation
cd source-process-demo
GOPROXY=off GOTOOLCHAIN=local /usr/local/go/bin/go build -mod=readonly -o /absolute/test-bin/bitcoin-p2p-source-demo .
chmod 0700 /absolute/test-bin/bitcoin-p2p-source-demo
cd ..
GOPROXY=off GOTOOLCHAIN=local \
  D12_P2P_STATE=/home/peter/naxa-btc-p2p-helper-state \
  NAXA_CORE_BIN=/home/peter/naxa-btc-scan-regtest-1/bitcoin-28.1/bin \
  /usr/local/go/bin/go test -mod=readonly -race -count=1 -timeout=180s .
```

The explicit `D12_P2P_HARDLIMITS=1` test fills only a locked dedicated test mount
until ENOSPC, deletes its own probe file, and OOM-kills only an owned test unit.
The memory exhaustion probe uses a 32MiB service to demonstrate kernel OOM
enforcement; the live Source test separately checks its actual 512MiB property.
It requires at least 3GiB available RAM. Never point it at a shared mount or run
it concurrently with another helper. Its absence/skip is not hard-limit proof.
