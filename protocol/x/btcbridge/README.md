# Bitcoin header, evidence and permanent-address SDK module

## Transaction inclusion evidence (D13-T02)

`MsgSubmitTxEvidence` and `Query/TxEvidence` are registered SDK services, normal
user messages, CLI commands and a bounded REST query. They use the independent
`protocol/bitcoin/evidence` core and SDK CacheContext stores, never local P2P
data or another database. There is no CreditDeposit, minter or bank write here.
T03 proposal admission and D14 issuance are separate, not enabled by these APIs.

Evidence submission requires both `params.enabled=true` and an explicit
`params.evidence.enabled=true`. Absent legacy evidence params are disabled.
Isolated defaults: K=2, max_records=4096, max_bytes=33554432,
max_position_refs=8. Params have no runtime mutation endpoint. Existing header
and address APIs keep their field numbers and behavior; default nodes do not
begin accepting evidence on upgrade.

The sender pays standard SDK fees; it does not choose ownership or an amount.
Raw wire transactions are at most 100 KiB with at most 32 sibling hashes.
The handler rechecks canonical membership and inclusion-counted confirmations,
stores one candidate atomically, and emits btc_tx_evidence_stored only on first
storage. Duplicate witness variants preserve the first audit bytes. Subsequent
SDK message failure rolls back the entire transaction's business state/events;
normal ante fee/sequence behavior remains unchanged.

Responses separate canonical/confirmations/confirmed from
position_binding=UNBOUND_INCLUSION_CANDIDATE and issuance_ready=false.
verification_scope=TXID_MERKLE_INCLUSION_ONLY does not validate scripts,
witnesses, UTXOs, unique positions or reserves. Orphans remain queryable with
confirmed=false. Use the exact block/index/txid reference, not just txid.

First-version deterministic host markers prohibit header submissions and
evidence in the same naxa block, in either order. Failures roll markers back.
Gas simulation uses the next execution height; the pinned SDK branches
checkState without tagging ExecModeSimulate, so the adapter handles that
check-state case too. Ordinary CheckTx does not execute message handlers.
This is not T03 ProcessProposal validation or a local synchronization vote.

```sh
dydxprotocold tx btcbridge submit-tx-evidence "$BLOCK_HASH" 0 "$RAW_TX_HEX" \
  --from alice --chain-id "$NAXA_CHAIN_ID" --node "$NAXA_RPC" \
  --gas auto --gas-adjustment 1.3
# For a nontrivial Merkle path, append sibling display hashes bottom-up.
dydxprotocold query btcbridge tx-evidence "$BLOCK_HASH" 0 "$TXID" \
  --height "$NAXA_HEIGHT" --node "$NAXA_RPC"
```

CLI hashes are standard 64-character Bitcoin display hex, converted to raw
chainhash bytes. RPC byte fields use base64. REST is GET
/naxa/btcbridge/v1/tx-evidence with network and the exact nested ref fields;
there is no unbounded evidence listing. These examples are not executed tests.

Module genesis adds `evidence.snapshot`; all evidence keys, reverse links,
byte/record limits and historical proofs are audited against the imported D11
headers before the combined header/registry/evidence cache commits. Export does
the same complete audit. Explicit `evidence.migrate_legacy=true` rebuilds a
trusted format-1 snapshot into an empty format-2 namespace; invalid data rolls
back all module initialization. No online reset, silent migration or automatic
discard of old data exists. Header/evidence phase markers are block-local host
metadata, intentionally not restored as an outstanding transaction on genesis.

## Existing header and address behavior

`keeper` currently hosts the SDK-independent `protocol/bitcoin` header core
inside transaction-local SDK KV/CacheContext stores. No LevelDB is opened by the
keeper and no core cache survives a transaction or query. Only isolated regtest
with rule version 1 is supported. A bounded permanent-address registry is hosted
by the same module; there is no issuer, Bitcoin signer or bank permission.
The module is registered in the app and static BasicManager,
with public Proto services, CLI and REST Gateway. It is disabled by default;
only an explicitly configured fresh regtest genesis can enable submission.

Public types are in proto/dydxprotocol/btcbridge/btcbridge.proto. The internal
host contracts remain separate from transport. Genesis initialization is explicit and atomic. Other
operations require existing header state and fail rather than initializing or
repairing missing data. Snapshot imports preserve recovery and verify config.
Genesis/snapshot provenance remains the host's trust responsibility.

A valid superior header batch exceeding rollback/storage limits returns a
successful SubmitResult with RecoveryRequired=true, preserving the safety latch
in the SDK transaction. Invalid batches return errors without changes/events.
Existing recovery rejects further submissions. An outer SDK transaction error
still discards all business state/events, including a new recovery transition;
standard SDK ante fees/sequence rules remain unchanged. Callers
must not mistake an internal cache write for a committed chain transaction.
Public handlers return the result without turning new recovery into an SDK
error. Clients must inspect it rather than interpreting code=0 as
"headers selected". Ready describes headers, not issuance/observer readiness.

Online operations use authenticated SDK state and bounded index/ancestor access,
not full historical scans. Full validation remains in snapshot import/audit.
At 100000 headers, measured status gas is 7418; a 128-header batch costs 2198064
gas under the test SDK settings. Each input additionally pays 5000 validation
gas; ancestor reads cap at 4096, transition path at MaxRollback+MaxBatch. These
numbers are test evidence, not an economic/security approval for production.

ABCI module errors distinguish disabled(2), bad request/header(3), wrong
network/rule(4), existing recovery(5), retry smaller batch(6), missing parent(7),
future header/retry later(8), unavailable state(9). A newly latched recovery is a
successful response with recovery_required=true, not error5. No public reset,
parameter mutation, mint, address generation or withdrawal message exists.

CLI examples (a separately running approved regtest environment is required):

```sh
dydxprotocold query btcbridge status --node "$NAXA_RPC"
dydxprotocold query btcbridge header "$BITCOIN_DISPLAY_HASH" --node "$NAXA_RPC"
dydxprotocold tx btcbridge submit-headers "$HEADER_HEX" --from alice --chain-id "$NAXA_CHAIN_ID" --gas 5000000 --node "$NAXA_RPC"
```

Headers are 160-character wire hex; query hashes use standard Bitcoin display
hex and the CLI converts them to raw chainhash bytes. RPC byte fields are base64.
Pin SDK query height when comparing multiple responses. Generate-only/offline
needs explicit account-number/sequence and omits chain-id per SDK CLI rules;
chain-id is used when signing. Fee/keyring/home options follow existing commands.
Examples are not claims that real node transactions were executed.

Scoped native generation: protocol/scripts/generate-btcbridge.sh. It requires
prepared gocosmos/grpc-gateway plugins, PyYAML and SWAGGER_PLUGIN pointing to a
pinned grpc-gateway v1.16.0 Swagger generator; it does not download tools or
regenerate/delete unrelated files. Existing shared Swagger models are retained.

Run on Ubuntu from `protocol`:

```sh
GOPROXY=off GOFLAGS=-mod=readonly GOMAXPROCS=2 go test -p 2 -tags=test_ledger_mock ./x/btcbridge/keeper
```

Core/keeper tests use real SDK IAVL/multistore without the full app. App tests
also cover signed delivery, rollback, signature/chain domain and recovery, with
the existing multi-instance determinism harness. No real node, real BTC asset
or production store upgrade is exercised. Whole-app export is an existing
unsupported operation; this module supplies its own genesis export/import.
Progress/evidence is in naxa-docs develop/D11 and spot-trade-plan/07. Header and
registry task completion does not accept the entire D11 stage or a live bridge.

## Approved permanent-address registration

The SDK-independent `bitcoin/registry` core owns immutable public configuration,
request/registration records, exact-script ownership indexes, sequence/version
and latched activation disputes. It uses the same atomic KV port, not SDK types.
Online calls read necessary records; full export/import verifies manifest digest,
all indexes, counts and references. Limits are 100 approved users/requests,
128 control scripts, 4 finalizers, 128-byte references and 1 MiB snapshots.

Registry genesis is separately disabled by default. Enabling it requires the
header module, matching SDK chain ID, regtest genesis/ScanAnchor, finalizer
accounts and a complete recipient-to-script/key/path/public-proof-reference map.
Only P2WPKH is accepted. Internal control scripts cannot be claimed as user
addresses. No `GenerationValid` flag, caller-selected checkpoint, secrets or
external key generator are accepted. Approval of a test mapping is NOT proof of
production distributed custody or a cryptographic HD generation proof.

`types/testdata/registry-regtest.json` is a RegistryGenesis fragment using D10's
public Alice/Bob/internal scripts and account addresses, with explicit public
test references. Its source is naxa-docs develop/D10/tmp/d10-closeout-20261015/
public-inputs. It is not a full chain genesis and does not enable headers itself.
Configure both switches and match the fresh chain ID; never patch a running
genesis or restart an old home with a new schema. No source wallet/key is shipped.

Request returns only processing state and the reserved non-secret reference.
Finalize requires the authorized SDK signer and exact approved evidence, and
takes its checkpoint from the accepted header chain in the same transaction.
Identical retries keep the original binding/checkpoint/version and emit no new
registration, including when the header chain is paused. Conflicting evidence is
rejected. A selected fork removing a checkpoint latches ActivationDisputed in the
same SDK cache. Reappearance/retry never clears it; there is no reset operation.
`head_ready` is not issuance permission; `issuance_ready` remains false.

Public commands (normal SDK signing, fee, chain-id, home and gas flags apply):

```sh
TX_FLAGS=(--chain-id "$NAXA_CHAIN_ID" --node "$NAXA_RPC" --home "$NAXA_HOME" --gas 2000000 --fees "$APPROVED_TEST_FEE")
dydxprotocold tx btcbridge request-deposit-address --from alice "${TX_FLAGS[@]}"
dydxprotocold tx btcbridge finalize-deposit-address "$REQUEST_ID" "$OWNER" "$SCRIPT_HEX" "$KEY_ID" "$PATH_REF" "$PUBLIC_PROOF_REF" 1 --from alice "${TX_FLAGS[@]}"
dydxprotocold query btcbridge deposit-address "$OWNER"
dydxprotocold query btcbridge lookup-script "$SCRIPT_HEX"
```

These examples require a separately approved fresh test chain/config; they are
not commands executed against a node during this task. Queries accept SDK
`--height` for a fixed state. Fixed pagination/change-stream APIs belong to T03.
Registry errors use codes 10 unauthorized, 11 binding conflict, 12 bad evidence,
13 unavailable state and 14 capacity, plus existing disabled/network/recovery
codes. SDK business state/events roll back on failure; ante fees/sequence retain
their existing semantics. State must not be initialized implicitly by a query.
CheckTx enforces the node's minimum gas price; an unfunded/zero-fee transaction
can fail before signature or registry validation. Distinguish codespaces/logs,
not just numeric error codes shared by different SDK modules.

## Fixed registry snapshots and changes

`query btcbridge registry-snapshot` returns registered bindings (including latched
disputes), the complete bounded control-script set, its frozen D10 script digest,
ScanAnchor, accepted tip and an exact snapshot locator. Requested candidates are
not user bindings. `registry-changes AFTER TO` returns registrations in (AFTER,TO],
where TO is the locator's registry_version (0 chooses the actual current query
version). Changes are NOT a safety-event stream: a reorg can latch a dispute with
no new registration/version. Refresh the latest full safety view every round.

Paging uses SDK PageRequest/PageResponse: default 25, maximum 50, total always
included; offset, reverse and count-total are rejected. Keep the exact response
snapshot JSON, limit and next_key. For every later page and fixed script lookup,
pass `--snapshot-ref "$SNAPSHOT_JSON" --height "$SNAPSHOT_HEIGHT"`; use the response
base64 next_key as `--page-key`. JSON uint64 fields use the SDK string form.
The server never switches a missing historical version to latest. Invalid/stale
references or cursors return SnapshotUnavailable; incomplete intervals return
RegistryGap. SDK pruning/loading failures can occur before module dispatch.

```sh
dydxprotocold query btcbridge registry-snapshot --limit 25 --node "$NAXA_RPC" --output json
dydxprotocold query btcbridge registry-snapshot --limit 25 --snapshot-ref "$SNAPSHOT_JSON" --height "$SNAPSHOT_HEIGHT" --page-key "$NEXT_KEY" --node "$NAXA_RPC" --output json
dydxprotocold query btcbridge registry-changes "$AFTER" "$TO" --snapshot-ref "$SNAPSHOT_JSON" --height "$SNAPSHOT_HEIGHT" --limit 25 --node "$NAXA_RPC" --output json
dydxprotocold query btcbridge lookup-script "$SCRIPT_HEX" --snapshot-ref "$SNAPSHOT_JSON" --height "$SNAPSHOT_HEIGHT" --node "$NAXA_RPC" --output json
```

The host seals each enabled registry block's actual ABCI ID in its own KV state.
SDK query reconstruction has neither a reliable HeaderHash nor historical header
height, so query locators use the seal inside the selected historical KV version.
No valid seal means no public snapshot. Genesis imports do not reuse old seals;
wait for a new valid block. Disabled modules do not write registry seals.

The core freezes one KV View, audits at most 100 users/128 controls and pages in
registration-ID order. Cursors are public consistency checks, not authenticated
RPC proofs. Clients must validate contiguous IDs, totals and control digest and
atomically persist the whole view before deriving D12 backfill work. A new view
does not authorize issuance: it hands off ScanAnchor and immutable ownership only.
No scanner, coverage votes, local task database, mint or redemption is implemented
here. State digests/cursors are query locators, not the D13 manifest/scope digest.
