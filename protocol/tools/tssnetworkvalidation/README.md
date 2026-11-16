# Independent TSS network validation tool

## Isolated Bitcoin Core validation (D18-T05)

`regtest --allow-regtest --state-parent <owned-private-parent> --core-bin
<pinned-28.1-bin> --rpc-port 19463 --report <new-absolute-report-path>` runs only
owned loopback regtest. Without explicit admission no Core data is created.
The existing fixed Core hashes, empty owned datadir, free port and at least
15 GiB available space are required. Data usage is observed at RPC boundaries
against 2 GiB, not enforced by a filesystem quota. The ordinary whole-run
deadline is 15 minutes; worker budgets are unchanged.

Eight scenarios cover two Refreshes, three/four-member Refresh, overlapping and
complete replacement, membership growth/shrink and threshold changes. Every
stage spends one pre-maintenance and one post-maintenance UTXO per child address
(220 payments per full run). Actual independent workers sign the exact public
template; Core's funding wallet never holds or signs with their TSS keys.
Bad witnesses must be rejected, good transactions accepted and confirmed,
replays checked and every input/recipient/change/fee reconciled. Unknown broadcast
responses query the original signed transaction, never a replacement payment.

The final report is an index of bounded public artifacts: receipts in batches
of 20, business RPC calls/actual exit codes in batches of 200 and one maintenance
report per scenario. Private homes, wallets, shares and wrapping keys are not
report artifacts. Failed runs remain failed even if some transactions confirmed;
owned Core cleanup uses its separate bounded context and only its own process.
This is a standalone validation tool, not another resident NAXA node binary.

Real Core tests require `NAXA_TSS_REGTEST=1` and `NAXA_TSS_CORE_BIN`; ordinary
offline test success does not imply those gated tests ran. See naxa-docs D18/07
for current execution evidence and limitations.

> License review is deferred to the pre-release audit by the project owner
> (2026-11-02), not a blocker for current functional development or bounded
> technical acceptance. Retain the existing dependencies and notices; no codec
> replacement is authorized by this deferral. Before release, public distribution
> or external service, verify NAXA's complete license and dependency obligations,
> including protobuf's unresolved authorization. See D18/06 section 7, L01-L05.
> Functional success does not establish license compatibility or release approval.

This Go-1.23.6 module owns a test CLI, public-plan coordinator and real-process
integration fixtures. It imports the repository-owned `../../tss` core through
the repository-owned core replacement. Explicit replacements also select the
controlled Taurus/Kyber/maintenance-suite copies under that core (dependency
replacements do not propagate). It never imports NAXA business components,
D17's centralized secret fixture, or local reference repositories.

The SAME `tss-network-validation` binary provides `init-identity`, `init-dkg`,
`worker`, `probe`, `dkg`, `root-status`, `root-recover`, `sign`, `refresh`,
`reshare`, `epoch-status` and `epoch-recover`.
Each worker is a separate process with its own locally generated
Ed25519 NETWORK identity. The coordinator only receives public descriptors,
creates a public manifest and reads public progress/final results. It never
loads identity keys or shares. Initial `dkg` is now implemented for 2-4 workers;
`sign` creates a fresh independent DKG then signs ten child paths with every
exact-threshold subset. `refresh`/`reshare` create isolated roots, run the selected
maintenance scenario and sign every path/subset with each maintained epoch.
T03 status is recorded in D18/04 and T04 status in D18/06; this is not a BTC wallet.

## Signing and maintenance validation

Use a new owned state parent and an unused report path for each run:

```sh
./tss-network-validation sign --state-parent "$STATE_PARENT" --members 3 --required-signers 2 --report "$STATE_PARENT/sign.json"
./tss-network-validation refresh --scenario refresh4 --state-parent "$STATE_PARENT" --report "$STATE_PARENT/refresh.json"
./tss-network-validation reshare --scenario all-new --state-parent "$STATE_PARENT" --report "$STATE_PARENT/reshare.json"
```

Supported scenarios: two-refreshes, refresh3, refresh4, replace, all-new, grow-shrink,
threshold-grow-shrink (2/3 -> 3/4 -> 2/3), threshold-same (2/3 -> 3/3 -> 2/3),
and continuous-rejoin (Refresh ABCD -> ABC -> ABD -> ABCD with 3 required -> ABC).
The continuous sequence checks retained members changing share slots and a
retired member rejoining; it does not change the supported production scale.
Each transition validates the preserved root, chain code, all ten derived
addresses, all original required-participant prepared signatures, local encrypted
candidate and active/retired barrier before starting new-epoch signing. The
coordinator never collects Configs or shares. A signing manifest names the full
committee but only the chosen signer subset participates in that session.

Maintenance broadcasts occupy one of 32 frame jobs, not one queue entry for
each fanout peer; the single sender expands the frame sequentially. Per-peer,
total frame and byte budgets still count physical sends. A timed-out or killed
maintenance is not permission to sign with the old epoch.

For a stopped worker, query `epoch-status --home ... --root-id ...`. To recover a
prepared/uncertain transition, save the ORIGINAL complete last maintenance
certificate from another worker's PUBLIC History.Steps and call
`epoch-recover --home ... --certificate ...`. The command verifies its signatures,
history and locally persisted candidate/vote before activation. It cannot replace
lost private material or synthesize missing votes. Restarting an old sign session
is always rejected; retry with a fresh session and fresh nonces.

The signing CLI commits a complete synthetic test payment, not a bare digest.
Each worker derives its own input/change script, validates the bounded canonical
request, rebuilds the fixed one-input/two-output transaction and recomputes the
Taproot DEFAULT digest before reserving a signing session or creating nonces.
The coordinator additionally executes each resulting witness in btcd's script
engine against that exact template. Funding amounts and prevout existence are
fixture assumptions, not chain-verified balances or a NAXA SignPermit. Version 1
rejects annex/script-path spending, witness-bearing templates and unknown,
duplicate or noncanonical payload fields. It does not authorize or broadcast
payments. T05 adds real regtest funding and independent Bitcoin Core acceptance.
No mainnet/testnet
or production-custody admission follows from these commands.

## Build and run (Linux, no Bitcoin/NAXA process)

Dependencies must already be verified in the cache. Use an explicit Go binary
and a NEW owned state parent; do not reuse a node home, keys or old report.

```sh
cd /home/peter/naxastack/v4-chain/protocol/tools/tssnetworkvalidation
TSS_GO=/home/peter/naxa-tss-validation-tools/go1.23.6-admission/go/bin/go
STATE_PARENT=$(mktemp -d /tmp/naxa-tss-network.XXXXXX) || exit 1
env GOWORK=off GOTOOLCHAIN=local GOPROXY=off GOFLAGS=-mod=readonly \
  "$TSS_GO" build -buildvcs=true -o "$STATE_PARENT/tss-network-validation" \
  ./cmd/tss-network-validation
"$STATE_PARENT/tss-network-validation" probe --state-parent "$STATE_PARENT" \
  --members 3 --report "$STATE_PARENT/public-report.json"
```

Use a fresh parent/report for another run. `--members 4` and `10` are also tested;
11/100 members fail capacity admission before creating state. The signing-count
metadata remains 2 for these communication probes; no signing is performed and
no NAXA production threshold ratio is selected.

For initial DKG, use the same binary and a new report path:

```sh
"$STATE_PARENT/tss-network-validation" dkg --state-parent "$STATE_PARENT" \
  --members 3 --threshold 2 --report "$STATE_PARENT/dkg-report.json"
```

Each worker creates its own separate authentication secret (`init-dkg`), then
its own random SDK contribution and local share. The coordinator receives only
signed public descriptors, manifests, public roots, activation certificates and
resource results. It never receives SDK Config, a share, or a wrapping key.
Every SDK public message needs an all-participant signed echo certificate;
private VSS contributions use authenticated encrypted unicast only.

Preparing a root durably saves its encrypted local Config before signing a
prepared vote, and saves the original vote before transmission. ALL members'
original prepared votes are required to activate, not merely the signing
threshold. Workers remain alive after SDK completion until all are active and
the coordinator cancels their lifetime. A failed run can leave a preserved
Uncertain root; do not delete its home or retry with a fresh DKG to bypass it.

After stopping its worker, inspect one home locally (root ID is hex):

```sh
ROOT_ID_HEX=$(jq -r '.Workers[0].Root.RootID[]' "$STATE_PARENT/dkg-report.json" \
  | awk '{printf "%02x", $1}')
umask 077
jq -r '.Workers[0].ActivationCertificate' "$STATE_PARENT/dkg-report.json" \
  | base64 -d > "$STATE_PARENT/activation.bin"
"$STATE_PARENT/tss-network-validation" root-status --home /absolute/node-home \
  --root-id "$ROOT_ID_HEX" --public-out "$STATE_PARENT/status.json"
"$STATE_PARENT/tss-network-validation" root-recover --home /absolute/node-home \
  --activation-certificate "$STATE_PARENT/activation.bin" \
  --public-out "$STATE_PARENT/recovered.json"
```

`activation.bin` is the exact binary activation certificate decoded from the
public report's base64 `ActivationCertificate`, not the complete report JSON.
Recovery requires the matching local candidate and original persisted vote;
it cannot create a missing share. Queries/recovery do not restart DKG or resume
old network sessions. Public output paths must not already exist.

`probe` starts each identity-generation child, obtains public descriptors and
assigns unique loopback TCP endpoints. It launches independent workers. A's
public statement requires ALL participants' signed echoes before one logical
delivery at every worker. A's private test message reaches B only; all other
workers must report zero private deliveries. No private payload is broadcast,
persisted in the public journal or printed.

Each child publishes an atomic bounded `ready` file outside its private home.
The parent verifies PID/identity/session/digest and delivery counts for ALL
children before signaling them to stop. Ready is not success. Final reports
are emitted only after joined cleanup and terminal journal persistence. Failed
children, deadline expiry, truncation or cleanup errors cannot become a passed
report. Ordinary shutdown sends signals only to process objects created by
this runner, never by process name or arbitrary PID.

## Public outputs, budgets and limitations

Report files are 0600, exclusive and atomically published, never overwritten.
Stdout contains one bounded final JSON object; stderr uses stable error codes
and public library diagnostics. Exit codes: 0 success; 2 config/unsupported
operation/capacity admission; 3 authentication/protocol/replay; 4 I/O/process
failure; 5 cancellation/deadline/live resource/cleanup failure.

Reports include actual child PIDs/peer IDs, network/session/manifest bindings,
logical delivery and physical frame counts, FD/goroutine before/ready/after,
owned tasks after close, RSS high-water mark, connection/stream observations,
journal size, close duration and the ACTUAL executable's Go/VCS/race/hash data.
Never archive private homes/identity.key/database contents as public evidence.

Budgets remain D18-T02's: 64 KiB frames, 32-slot inbox/outbox, 8 MiB per direction,
1024 frames per peer/4096 per session, 4 MiB/4096 logical journal records,
32 MiB DB observation, 256 MiB worker RSS, steady goroutines <=256 and close
<=5 seconds. Physical retransmissions consume budget. These are small-scale
development limits, not NAXA-node production or future signing budgets. DKG
additionally limits SDK envelopes to 8 KiB, Data to 4 KiB, root certificates to
32 KiB, local Config to 64 KiB, a session to 60 seconds and observed synchronous
SDK steps to 2 seconds. A step limit detects overrun after the bounded SDK call;
it is not Go-level preemption of an arbitrary cryptographic calculation.

The Linux, fixed-IP TCP/Noise/yamux exclusions in core README and D18 execution
records remain mandatory. No remote DNS, HTTP service, NAT mapping or default
transport fallback is permitted. Same-UID test processes are not operational
custody isolation; full-backup rollback, public-network resilience and production
KMS/security remain outside this task. Local DKG shares are encrypted at rest,
but keeping the wrapping key in the same home does not solve those threats.

## Tests

```sh
go test -mod=readonly -count=1 ./...
NAXA_TSS_P2P_INTEGRATION=1 NAXA_TSS_WORKER_RACE=1 \
  go test -mod=readonly -race -timeout=300s -count=1 -v ./...
go vet -mod=readonly ./...
go mod verify
```

Run independently under Go 1.23.6 and Go 1.26.6 with GOWORK off and toolchain
auto-switching disabled. `NAXA_TSS_WORKER_RACE=1` builds real children with race
instrumentation; parent `go test -race` alone does not instrument child binaries.
Default tests do not start workers. Explicit integration covers two rounds each
of 3/4 members, a 10-member smoke test, interrupted dialing, wrong identity,
and SIGKILL -> old-session refusal -> new-session success with unchanged identities.
Fault orchestration lives only in integration `_test.go`, not public CLI flags.
Temporary build artifacts are not committed. `NAXA_TSS_DEBUG_PARENT` optionally
retains private diagnostic state outside Git; it must point to a new owned 0700
test parent and is not a deployment parameter.

Formal NAXA deployment still runs only one resident `dydxprotocold` process.
D19 embeds the core; it does not deploy this verification CLI as a sidecar.

## T06 bounded workflow and fault verification

```sh
tss-network-validation soak --state-parent /absolute/new-owned-parent \
  --duration 30m --min-sessions 100 --report /absolute/new-owned-parent/report.json
```

The parent must already be owned and mode 0700; report output must not exist.
The CLI alternates Refresh and threshold growth/shrink, uses actual independent
workers and public signing requests, and requires both elapsed duration and the
minimum successful signing-session count. Supported duration is 30m through 1h.
It does not connect to Bitcoin, mint assets, collect shares, or run as a sidecar.
Only the separate explicit regtest fault test starts an owned Bitcoin Core.

Each workflow ceremony still starts new worker processes. A different test-only
persistent-worker fixture proves same-process repeated-session cleanup; do not
describe ordinary CLI results as persistent-host or production-node evidence.
`NAXA_TSS_T06_INTEGRATION=1` explicitly admits the persistent/fault integration
tests. It is not interpreted as a production worker fault instruction.

The supervisor and owned workers are sampled through `/proc` with PID start-time
checks. Worker final summaries separately expose VmHWM and owned-task cleanup.
Sampler files and stage reports are bounded public fragments; the final report
is an index. No wallet, home database, private share, nonce or RPC credential is
exported. RSS is limited to 256 MiB per process; supervisor FD headroom is 64 and
thread observation limit 128, with post-cycle FD returning to its warm baseline.
These are isolated-test budgets, not NAXA production sizing recommendations.

The ENOSPC test requires `NAXA_TSS_T06_ENOSPC_DIR` to name the exact admitted empty
owned <=1 GiB tmpfs. It refuses ordinary directories, links or occupied volumes,
checks RAM headroom, and removes only its own fresh test directory afterward.
Never point a fill test at the repository, home directory or root filesystem.
