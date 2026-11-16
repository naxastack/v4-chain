# Permanent test-address registry

## Derived address registry (format 2)

The derived registry has one protocol address capacity:
`MaxDerivedAllocations = (1 << 31) - 65536` (2,147,418,112). Pending allocations
and imported legacy entries consume that capacity; retries retain the original
binding. There is no configurable allocation quota. Invalid child indices still
consume the separate non-hardened derivation space, with at most 16 attempts per
request; capacity does not guarantee that every possible child is valid.

Public revisions count control additions and registrations, with a derived
upper bound of `2*C + 128`. Policy and safety versions are separate checked
counters. Storage row counts are audited, not used as an address admission quota.

`AuditDerivedState` and `ExportDerivedStateTo` use a fixed KV view and bounded
per-row working memory. The audit verifies ordered manifests without a revision
bitmap. Streaming export propagates cancellation and writer failures. The
`ExportDerivedState`/`ImportDerivedState` JSON interfaces retain their 128 MiB
byte limit. None of these APIs exports or restores the entire chain.

## Legacy approved-manifest test registry

This deterministic core uses `bitcoin/kv` for atomic state transitions. It has no
Cosmos, RPC, clock, wallet, key derivation, signing, scanning or issuance imports.
The SDK adapter lives in `protocol/x/btcbridge/keeper/registry.go`.

An immutable approved regtest manifest maps each user to one P2WPKH script and
non-secret custody/path/generation identifiers. Request reserves that mapping;
Finalize consumes only authorized evidence and a host-validated accepted tip.
Identical retries are inert across tip movement or recovery. ScanStartBlock
records a host-selected scan origin, not an address activation condition. Forks
do not disable registered addresses.
Only a successful new registration increments the registry version. User script
identity is checked exactly, with SHA256 index keys and original-byte checks.

The manifest is a test assumption, NOT a cryptographic proof of custody. The host
must validate SDK signers/domain, block IDs and the actual selected scan-start block. Return values are invalid on
error. State is authenticated host data; direct concurrent storage mutation is
unsupported. Full Export/Init verify manifest/index/count/reference consistency,
but cannot authenticate historical block IDs or replace trusted snapshot origin.
Init never overwrites existing state. No reset, address rotation or deletion API
exists. Settings/Get/Lookup are not T03 snapshot pagination/change-stream APIs.

Limits: 100 approved requests including registered users, 128 control scripts,
4 authorized finalizers, 128-byte printable references, 1 MiB operational input.
No backend is implicitly opened by this package. Run from `protocol/bitcoin`:

```sh
GOPROXY=off GOFLAGS=-mod=readonly go test -race ./registry
```

Tests use temporary LevelDB databases, synthetic public entries and explicit
fixture tips. SDK/app tests separately prove real header/context integration;
passing this core alone does not accept on-chain registration or asset issuance.

## Audited snapshot pages

`Capture` freezes one bounded atomic KV View, then reuses the full registry audit.
The returned owned image contains registered bindings only, immutable public
control scripts and a query fingerprint. Pending recipient-to-script mappings
are omitted. `Snapshot.Page` orders by registration ID and binds the public
cursor to the host's exact block/view identity, purpose, interval and page size.
Default 25, maximum 50; cursor at most 1024 bytes. `Snapshot.Lookup` resolves only
this captured image. Read errors invalidate the result; never mix pages/views.

The host must supply a trustworthy committed view identity and historical state;
this core does not load chain heights, authenticate RPCs or manage pruning.
The SDK adapter adds real block seals, D10's canonical control digest and standard
historical-query/pagination transport. This package adds no SDK/Proto dependency.
Registry changes describe new registrations. Clients must use a consistent
committed view for each scan. No local scanner tasks
or issuance permission are produced. Tests include real LevelDB reopen/cursor
continuation, reversed request/finalize order, corruption and cross-view refusal.
