# Bitcoin core

`observation` is the shared frozen D10 payload codec/digest implementation used
by the core and observer. `evidence` is the SDK-independent D13-T02 inclusion
candidate verifier and caller-transaction storage layer. Its current tests do
not imply SDK message/query/genesis integration, unique-position certification
or whole-stage acceptance. See each package README for limits and boundaries.

SDK-independent production-source home for naxa Bitcoin functionality. This is
not a standalone bridge or an accepted D11 stage. No asset issuance is enabled.

`headers` provides a deterministic header-chain core: `New` is memory-only;
`Open` uses the atomic `kv.Store` port. `OpenExisting` requires existing state and
fully audits it. `OpenTrusted` is a bounded online entry exclusively for host-
authenticated state previously validated/written by this module. Never use it
for arbitrary external data. `leveldb` is a synchronous isolated-process adapter;
the SDK module uses SDK KV/CacheContext, never an external LevelDB.
It imports btcd v0.24.2 (ISC license) for header sanity, contextual difficulty,
MTP, work calculation and wire decoding; it does not copy Babylon code or import
reference projects. btcec/v2 is pinned to v2.3.2 to match naxa's effective version.

Supported bases are the built-in mainnet/testnet3/regtest genesis blocks. Tests
include real mainnet genesis-through-32256 history and a real-PoW synthetic
shorter/heavier retarget fork. Public SDK scope is regtest only; testnet3 is not
accepted as a runtime deployment. Built-in btcd checkpoints are
skipped, not PoW, difficulty, version or MTP checks. Header batches must include
known ancestry in parent-first order. Validation uses the supplied consensus
block time, never wall-clock time or RPC. Equal work preserves the selected tip.
Only winning ancestry is retained; callers must resubmit unselected forks.
Previously selected orphan headers remain available for reorganisation ancestry.

Invalid batches are inert. A fully verified superior chain exceeding configured
rollback/storage/transition limits latches recovery and disables confirmations/readiness.
There is no ordinary submit or administrative reset to bypass recovery. Recovery
evidence is persisted with metadata, revalidated on open/import and not cleared
by a restart. New stored chains initialize LastProgress from the supplied host
consensus time. Submissions cannot move that time backwards.

Storage schema v2 keeps height + raw header + 32-byte big-endian cumulative work
(116 bytes), count metadata and canonical height/hash indexes. The original node
namespace is retained, with an explicit format marker; canonical indexes use a
v2 namespace. Header/index/metadata changes share one atomic batch. Full open and
import recompute work and validate indexes/ancestry. Online access trusts only
authenticated host state, checks requested records, and loads necessary parents
with a 4096-read cap. Reorg rollback is capped by MaxRollback; total transition
path by MaxRollback+MaxBatch (default256). Read-budget exhaustion is retryable
and cannot latch recovery before complete validation. New SDK requests also pay
a fixed 5000 gas per input header, in addition to metered KV access.
Export sorts records deterministically; import checks ancestry, PoW/context,
selected work, tip and recovery evidence before writing an empty namespace.
It never replaces an existing chain. Snapshots are operational inputs, not a
public transaction format or an authenticity proof. Their metadata must come
from a trusted host snapshot/genesis process; structural checks do not prove
historical revision/LastProgress authenticity. Input is limited to 64 MiB and
configured record count. Tests cover 100000 stored headers and maximum batches;
these are isolated regtest limits, not production safety approval.

Old v1 snapshots are fully revalidated and imported as v2. Existing v1 databases
are not silently rewritten: export with the original implementation first, then
import into an empty new store. Never delete metadata or historical markers to
bypass migration/recovery. Existing SDK databases require a separately planned
store upgrade before this new module is deployed; do not replace a live binary
without that migration. D10 preserved node data is not altered by these tests.

Only one live Chain owns a namespace. Compare-and-swap metadata rejects stale
writers. A backend error may have an uncertain commit outcome: the old instance
disables readiness/confirmations/export and must be reopened and verified; it
does not retry the write. Tip remains an audit value, not a readiness promise.
Direct store mutation, retained callback handles and callback re-entry are not
supported. Close the store after all users finish. No automatic repair/reset or
historical pruning is provided. Tests use temporary databases only.

The SDK module lives in `protocol/x/btcbridge`, with public signed submission,
bounded query/CLI/Gateway and app registration. It is disabled by default and
supports only explicitly enabled isolated regtest genesis. Handlers/queries
never implicitly initialize missing state. Atomic tip revision and canonical
membership provide the future consumer invalidation fence; coverage/issuance
consumers are not present and issuance readiness is always false.
**No production or real-asset deployment is approved.**
Header inclusion alone does not prove transaction position, observation
completeness, reserves or permission to issue assets.

Run on Ubuntu from this module:

```sh
GOPROXY=off GOFLAGS=-mod=readonly go test ./...
GOPROXY=off GOFLAGS=-mod=readonly go test -race ./...
GOPROXY=off GOFLAGS=-mod=readonly go vet ./...
```

Progress and remaining acceptance conditions are tracked in naxa-docs develop/D11
and spot-trade-plan/07, not inferred from passing isolated tests.
