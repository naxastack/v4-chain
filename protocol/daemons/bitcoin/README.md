# Embedded Bitcoin node configuration

## Local registry installation budgets

`--btc-observer-registry-max-rows` defaults to 100000 and
`--btc-observer-registry-max-bytes` defaults to 134217728. These bound the local
installed index, staging rows and pinned versions, not the number of addresses
the chain permits. They must fit the node's existing total observer store
budget (250000 records/512 MiB in the current isolated configuration).

The complete verified address view resides in the DB. The positive LRU cache
contains at most 64 entries/1 MiB; a miss queries the pinned DB view. Installation
uses bounded pages and atomic cursors. Budget exhaustion reports
`waiting_registry_budget`, retains completed state and does not publish a
partially installed view as complete. Restart with sufficient registry budget
can resume. Missing historical scan material is a distinct waiting condition.

A local registry budget failure does not invalidate Bitcoin admission by
itself: the runtime still refreshes admission against the authenticated Bitcoin
source. Actual Bitcoin source failures retain their normal invalidation and
shutdown/recovery behavior. Corrupted scheduler counters remain corruption,
not a retryable budget condition. The fixed chain address capacity is separate
from these operational storage limits.

The node still requires only `dydxprotocold`. BTC workers are independent Go
packages inside that process. No helper, sidecar, wallet or Bitcoin RPC credential
is configured. This is an explicit regtest-only, read-only single-block T01 task,
not production BTC support or the T02 continuous/persistent scanner.

The `start` flags are:

| Flag | Default / requirement when enabled |
| --- | --- |
| `--btc-observer-enabled` | `false` |
| `--btc-observer-height` | `-1`; must explicitly select 0..4096 |
| `--btc-observer-peers` | One or two comma-separated numeric loopback P2P peers |
| `--btc-observer-quota-root` | Existing kernel-limited filesystem <=1 GiB |
| `--btc-observer-state-dir` | Dedicated immediate child of quota root |

Enable the node's own API with `--api.enable=true` and an explicit
`--api.address=tcp://127.0.0.1:<port>` (numeric IPv6 loopback is also allowed).
The expected chain ID is taken from BaseApp, normally loaded from genesis by the
existing start command. Registry/header modules must be explicitly initialized
for isolated regtest and a complete control domain. Registration data comes
from the existing fixed snapshot API, not a thread-unsafe background Keeper.

Only local transport state and Detected facts are observed. Log markers
`BTC_OBSERVER_STATE` and `BTC_OBSERVER_JOINED` include the node PID and phases.
`observed` means the single complete read finished and its source closed; it
does not mean Credited, accepted coverage or eligibility to issue anything.

Read copied local diagnostic state through `App.BitcoinObserverStatus()`; this
adds no public query schema or consensus state. Disabled configuration never
opens Bitcoin files or queries the registry. Invalid enabled configuration
fails construction. Runtime failures stop BTC work without killing the node.

Build/test with the admitted Go1.26.9 toolchain for this delivery. The minimum
module Go declaration alone is not its security acceptance version. See
`bitcoin-observer/third_party/neutrino/UPSTREAM.md` for source/provenance.

`node_test.go` runs real node/Core fixture executables only with explicit
`NAXA_NODE_BIN`, `NAXA_CORE_BIN`, `NAXA_P2P_QUOTA_ROOT`. These are test-only
processes, not deployment dependencies. Generated private fixture files remain
in temporary directories and are never logged or committed.
