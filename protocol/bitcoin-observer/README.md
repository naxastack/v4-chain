# Bitcoin observer

Fork publication has a separate `headerfeed` cursor: while the selected P2P
fork is not yet accepted by D11, it stages immutable full blocks and Header
work atomically without switching business history, facts, coverage or health.
The cursor is local publication progress, never chain acceptance. Recovery
audits its account binding, raw blocks and exact queued work; damaged metadata
fails closed. Normal business reorg still requires D11 alignment.

Physical location: `protocol/bitcoin-observer`. The existing Go module/import
identifier is intentionally unchanged; `protocol/go.mod` resolves it with the
local `./bitcoin-observer` replacement. It is a library inside dydxprotocold,
not another deployment process. Because this is a nested Go module, run its
tests explicitly; `go test ./...` from protocol does not recurse into it.

Independent D12 Go packages. Deployment must use one resident
`dydxprotocold` process with BTC components embedded outside consensus callbacks.
These packages are bound to the node lifecycle through `protocol/app` and import no Cosmos
SDK or naxa app. walletdb is only the source's storage driver, not a wallet,
key or TSS feature. The default is disabled. Explicit heights 0..4096 retain
the T01 single-block diagnostic; height -1 with a public observer account selects
the T02 durable continuous worker. Neither mode signs or issues assets. Standalone tools
are validation only, never deployment requirements.
Only isolated regtest and an explicitly trusted, synchronized loopback naxa API
are accepted. A public snapshot digest is not a proof of remote chain state.

## T02 continuous mode (development, not accepted)

`--btc-observer-enabled --btc-observer-height=-1
--btc-observer-account=<public-account>` selects a single serial worker in the
existing node process, using the configured peers, quota root and state directory.
The source directory and `<state-dir>-observer` database are siblings on the same
pre-existing kernel-limited mount. The observer has a 512 MiB logical budget;
that is not a filesystem allocation guarantee. Full raw blocks, forward Header
work, fixed registry snapshots, backfill and local candidates share durable state.
Candidate assembly does not imply qualified chain coverage. No D13 transport is
installed by default: `waiting_transport` leaves messages pending, never acked.
The health producer queues local declarations only when a fresh local P2P
readiness sample, complete stored prefix and fixed accepted tip align. Same-tip
refreshes use a 20-committed-height cadence; epoch/tip changes create new work.
Actual received height is assigned by the chain, not this local schedule. D13
must reject stale epoch/tip and old receipts below the desired received height.
An offline cached tip must not be interpreted as a healthy current network.
The controlled library adds only a handshaken sync-peer guard to IsCurrent;
this is not an independent proof of Bitcoin network consensus. Live acceptance
of readiness, continuous recovery and resource faults is still pending.

A read deadline stops the admitted BTC service. The worker joins it before
reopening in place, preserving all observer state. At most three replacements
are allowed per Runtime; exhausted allowance, unexpected closure, quota faults
or durable-state corruption stop the BTC worker rather than clearing its DB.
Node state logs distinguish local facts/candidates and heartbeat work from
qualified coverage or chain health. Continuous-mode height/hash identify the
last selected stored block, not a peer's advertised height. No subprocess is
launched for recovery.

Package tests use injected structural blocks and temporary databases, not a live
Bitcoin/naxa network. The complete-node test gate remains at least 15 GiB free
on the host root filesystem; it has not been waived for T02.

## Delivered boundary

- `p2psource`: in-process bitcoin-p2p-source backend/lifecycle contract and
  bounded genesis-prefix history; no process launcher or IPC.
  `p2psource/neutrinobackend` binds the controlled public-v0.17.1 library with
  explicit cancellation, file closure, bounded storage and no reference-checkout
  dependency. `noderuntime` owns node Context, cancellation and joined cleanup;
  see [scope and admission](p2psource/README.md). Historical process experiments
  moved to `tools/supervisedp2pvalidation` and are not new-architecture acceptance.
- `registry`: read D11 gateway JSON at one fixed snapshot/height, validate complete
  control scripts, digest, consecutive ownership IDs, page totals and cursors.
  Unknown controlled scripts remain discoverable without a registered owner.
- `rpc`: mature btcd `btcjson` request/result codecs plus bounded standard HTTP.
  The exported surface contains only block hash, raw complete block and confirmed
  transaction-location reads. No signing/broadcast/payment operation exists.
- `scan`: decode complete raw blocks/transactions using btcd wire; check exact
  decoding, transaction sanity, unique txids, complete Merkle root, parent and
  source positions; inspect every input/output with integer satoshi values.
  Resolve every non-coinbase input from an earlier same-block transaction or its
  complete historical block. Missing prevout/position stops the whole result.
- Each related transaction includes raw bytes, header, actual full-block index
  and Merkle siblings. Related transactions include their required prevout
  evidence, including external inputs. No output-count, dust or memo filter.
  Genesis is recorded without any coinbase event. Other coinbase outputs are
  facts only; they are not declared issuable. Results do not assign credit status.

This is NOT transaction script/witness verification, a Bitcoin full validator,
chain-side SPV, coverage certification, confirmation/activation classification,
mint, HD address generation or redemption. Merkle branches alone do not uniquely
authenticate odd-leaf positions; actual indices come from independent full-block
reads. The chain must independently apply D13/D14 safety gates.

## Limits and next stage

RPC: two concurrent requests per client, 10-second timeout, at most 8 MiB response,
loopback HTTP only, no redirects. Core must be unpruned with txindex available for
historical prevout lookup. Read failures return errors, never a skipped block.
No retries or scan positions are hidden in this module.

Default single-read limits: 4 MiB raw block, 100 KiB per transaction, 4096 controlled
events, 1 MiB conservative discovery evidence/event budget, 128 previous blocks
and 8 MiB total decoded source bytes per call. Exceeding a bound stops; it does
not truncate or split a block. These isolated admission bounds are not production
capacity approval; the evidence estimate is not SDK transaction serialization.
D13 must measure actual encoded payload/gas and enforce the smaller allowance.

D12-T02 owns durable snapshot/task installation, cache, backfill, chain-change
recovery, outbox and atomic checkpoint. `scan.Read` never advances a persistent
watermark. Its parent/hash checks return a discontinuity for T02 to handle. A
single-block result or demo output is not a durable scan or qualified coverage.

## Test and run on Ubuntu

```sh
cd /home/peter/naxastack/v4-chain/protocol/bitcoin-observer
GOPROXY=off GOFLAGS=-mod=readonly GOMAXPROCS=2 /usr/local/go/bin/go test -race -p 2 -count=1 ./...
GOPROXY=off GOFLAGS=-mod=readonly /usr/local/go/bin/go vet ./...
GOPROXY=off /usr/local/go/bin/go mod verify
```

`TestLiveCoreCompleteDiscovery` requires explicit `D12_LIVE_CORE=1`. It uses the
existing D10 isolated Core 28.1 directory, prepares regtest-only wallet payments,
mines one block and tests real full-block/prevout discovery. It never exposes
keys/cookies. Its registry is a labelled local fixture, NOT an on-chain binding.
This test is not safe to enable against any real-money environment; the endpoint,
genesis and directory are deliberately fixed. Without opt-in it is skipped, not
reported as live validation.

Historical one-shot validation only, not a deployed node command (requires a
synchronized naxa API with D11 enabled):

```sh
GOPROXY=off GOFLAGS=-mod=readonly /usr/local/go/bin/go run ./tools/observer-demo \
  --bitcoin-source rpc --bitcoin-rpc http://127.0.0.1:18443 \
  --cookie /home/peter/naxa-btc-scan-regtest-1/bitcoin/regtest/.cookie \
  --naxa-api http://127.0.0.1:28117 --chain-id naxa-btc-scan-regtest-1 --height 111
```

The height is an example, not an automatic resume point. The demo emits one
Detected-fact JSON document, changes no database and sends no naxa transaction.
It must not be pointed at the old D10 naxa process (which has no D11 module).

The command above is an explicit historical RPC comparison. The optional process
experiment uses `--bitcoin-p2p-source-demo` and the instructions under tools;
its tmpfs/systemd prerequisites apply only to that old experiment. Do not deploy
it as a node service or count its results as embedded architecture acceptance.
Production P2P binding has no default stub and must not fall back to RPC. History
is a bounded T01 in-memory prefix, not a persistent T02 index.

## Reuse and provenance

btcd v0.24.2 supplies `wire`, `blockchain`, `chainhash`, `btcjson` and integer
transaction parsing, sanity and Merkle-tree primitives. Direct/transitive module
versions and hashes are in go.mod/go.sum. Third-party source stays in Go's module
cache; it is not patched here.

THORNode b08d81f79275093b0fcb753e0d68ff1c16c51cb8 (MIT) is the design reference:
`bifrost/pkg/chainclients/utxo/rpc/rpc.go` read-only separation and
`bifrost/blockscanner/blockscanner.go` fail-at-current-height flow. No THORNode
source is copied: its client links go-ethereum/ZEC/chain-specific dependencies,
and its vault/memo/float/output-limit behavior is inappropriate here. btcjson
replaces its RPC codec; standard HTTP permits a response-size cap and context
cancellation unavailable through the pinned rpcclient's public HTTP surface.
Backfill/persistence adaptations remain T02. Babylon is a read-only structural
reference; no Babylon code/dependency is copied or modified.

Canonical payloads now use `protocol/bitcoin/observation` and its single shared
generated `wire` package. The former observer-private codec/types have moved;
the six D10 golden byte/digest fixtures remain unchanged. Production schema is
`proto/naxa/btc/validation/v1/phase1.proto` at repository root; regeneration
instructions are in the shared package README. Never import the historical D10
tool module into production or retain a second generated registration. This is
encoding consolidation, not D13 chain submission, coverage or issuance approval.
