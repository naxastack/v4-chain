# TSS validation experiment

Independent Go module; no Cosmos, CometBFT or NAXA application imports. It is
not a production wallet and is never a node deployment requirement.

Fixed Taurus module: `github.com/taurusgroup/multi-party-sig` at
`d489e309bba491d9cfb565dee14d76900948e497`. The GitHub repository now lives at
`taurushq-io/multi-party-sig`; the module retains its original organization path.

Run on Linux with `GOWORK=off GOTOOLCHAIN=local`:

```sh
go test -mod=readonly ./... -count=1
go test -mod=readonly -race ./... -count=1
go vet -mod=readonly ./...
go build -mod=readonly -o /tmp/tss-validation-demo ./cmd/tss-validation-demo
/tmp/tss-validation-demo offline --report /tmp/new-public-report.json
```

The executable tests ten standard nonhardened BIP32 public paths, BIP341
key-only Taproot, real Taurus FROST BIP340 signatures, two Refresh rounds,
member migration ABC->ABD/DEF and continuous ABC->ABCD->ABC with two signers
still required. Offline evidence covers all legal signer pairs (six for four
members); a separate unit test checks 100 public derivations. Repair computations are
ported from fixed ZF RTS sources; see `third_party/zf_frost/README.md`.

All shares coexist in process memory. Initial dealer allocation is not a DKG.
Old threshold shares remain able to sign; single-node side-channel risk is
explicitly deferred. No secret persistence, secure erasure, real network
transport, NAXA integration, testnet/mainnet funds or production safety is claimed.
Reports contain public outcomes only, never SDK messages or secret payloads.

Maintenance candidates are validated before return: immutable root/chain code,
exact members/epoch, changed public shares for Refresh, all three derived paths
and every legal signing subset. A no-op Refresh is retried at most three times.
The public report includes verification-share points, not secret share hashes.

The in-memory session ledger rejects active and terminal ID replay. Its hard
capacity is 4096 public IDs per process; IDs are never evicted to permit reuse.
Reaching capacity requires a new process, not a reset/reuse of old sessions.
This is not cross-process nonce rollback protection. Each driver also limits
queued messages to 64, individual Data to 16 KiB and cumulative delivered Data
to 1 MiB; these are not total-process memory guarantees.

CLI exit codes are 0 for success, 2 for parameters/report I/O, 3 for cryptographic
validation failure, 4 for the regtest RPC/payment loop and 5 for cancellation,
deadline, resource budget exhaustion or owned-process cleanup failure.
Payment plans bind a private copy of their initial input/amount approval;
mutating public plan fields together with a transaction cannot amend approval.
This local invariant does not replace NAXA production payment authorization.

## Explicit, isolated Core regtest suite

Default tests do not start Core. Use a new empty owned directory with mode 0700,
fixed Core binaries and a verified unused loopback port. Do not reuse a node,
wallet, datadir, cookie or report. The command starts and stops only its own Core
child, never deletes data, and retains the test datadir for inspection.

```sh
STATE_DIR=$(mktemp -d /home/peter/naxa-tss-regtest.XXXXXX) || exit 1
/tmp/tss-validation-demo regtest \
  --state-dir "$STATE_DIR" \
  --core-bin /home/peter/naxa-btc-scan-regtest-1/bitcoin-28.1/bin \
  --rpc-port 19463 --report /tmp/new-regtest-public-report.txt
```

Each run covers five cases: two native Refresh rounds, ABC->ABD, ABC->DEF,
ABC->ABCD and ABCD->ABC. The first four start independent trusted fixtures;
the last reuses the actual grown ABCD fixture and the same root/addresses.
For EACH of ten paths it funds 100000 sat before maintenance and another
100000 sat to the SAME address afterward. Current shares (including a new
member in replacement/growth cases) sign both payments: 50000 recipient + 48000 change
and 2000 fee. Core must reject a corrupted witness, accept/confirm the real
transaction, show the old input spent and the exact outputs, and show that
duplicate broadcasts do not create another payment: 100 payments per run.
Membership is bounded to three or four nodes with a fixed signing requirement
of two, not arbitrary threshold changes or consensus voting weights.
Reports contain public
raw transactions and before/after RPC results only. Two complete runs require
two fresh state directories and reports.

RPC calls use literal arguments, cookie authentication, 30-second deadlines
and 1 MiB limits on each output stream. Amounts use exact decimal-to-satoshi
conversion. Cleanup has an independent deadline and retries stop during early
startup. The complete run has a three-minute deadline. A failed run may leave
an empty reserved report, never a success JSON; do not overwrite it to retry.
No fsync/close guarantee for the Core database or crash-recovery claim is made.

To explicitly run Core integration and cancellation tests on Linux:

```sh
NAXA_TSS_REGTEST=1 NAXA_TSS_STATE_PARENT=/home/peter \
NAXA_TSS_CORE_BIN=/home/peter/naxa-btc-scan-regtest-1/bitcoin-28.1/bin \
NAXA_TSS_RPC_PORT=19463 \
go test -mod=readonly -run '^TestCoreRegtest' -v -count=1 .
```

These tests are not public Bitcoin network, real DKG, persistent key storage,
production custody or NAXA integration validation.
