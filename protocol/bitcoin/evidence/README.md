# Transaction inclusion candidates

SDK-independent D13-T02 core. `Verify` uses authenticated D11 headers, btcd
MsgTx decoding/sanity/non-witness txid and HashMerkleBranches, plus the D10
branch shape guards. The original D10 comparison refers to Summa commit
fb2a61e7a941d421ae833789d97ed10d2ad79cfe, golang/btcspv/bitcoin_spv.go
(Apache-2.0); its license is retained under notices. No comparison or local
reference repository is a runtime dependency. The production path uses btcd's
hash primitive, not an imported test package or copied SDK module.

Only isolated regtest genesis/rule 1 is supported. Raw transactions are limited
to 100 KiB and proofs to 32 siblings; impossible serialized input/output counts
are rejected before decoder vector allocations. Odd-leaf adjacent position
aliases can both verify. Neither proof success nor transaction sanity proves
unique position, scripts, witnesses, UTXOs or complete block validity.

Candidate values have private fields and copy-returning accessors. Only a fresh
Verify result can be passed to StoreCandidate; audit-loaded records cannot be
promoted by saving them. The host must verify and store in one stable execution
view, propagate every error and roll back all writes/events on failure. The
core never starts a transaction or performs network I/O. Its HeaderReader must
use authenticated host state without recursively entering the host's store.

StoreCandidate binds the domain and explicit immutable logical limits, retains
first raw bytes, and indexes positions and outpoint-reference candidates in one
caller transaction. Witness-only changes with identical non-witness content
are idempotent, not authenticated witness upgrades. Logical limits are not
filesystem quotas. LoadCandidate rechecks historical inclusion, metadata and
index links; orphan records remain queryable for audit. ResolveOutput additionally
requires canonical, ready headers and an earlier spending position, but still
returns candidate content, not D13-T03 qualified position or fund authority.

`VerifyInclusionAtView` checks the configured inclusion-counted depth against
one authenticated committed `AcceptedHeaderView`. The host guarantees its
canonical flags and tip describe the same chain. Arithmetic uses uint64; this
does not grant unique-position or unspent authority.

New writes use storage metadata/binding format 2, with bounded, sorted lists of
candidate txids per position instead of exclusive first-candidate ownership.
`MaxPositionRefs` limits both candidates per position and locations per txid.
Legacy format 1 remains audit-readable; writes return `ErrMigrationRequired`.
`MigrateLegacySnapshot` explicitly audits and rebuilds into an EMPTY destination,
leaving the source unchanged. The host must atomically activate the replacement
and retain recovery evidence; no live SDK store migration is wired here.

`Export` and `ValidateSnapshot` audit the complete evidence namespace, historical
proofs, all reverse links, unknown keys and exact record/byte accounting.
`Import` requires an empty namespace and caller-owned atomic transaction.
Its writer must additionally implement prefix `ForEach` including staged writes
and deletes (the shared LevelDB adapter now does). Canonical, bounded snapshots
preserve orphans without restoring current authority. Failed writes MUST abort
the caller transaction; these functions do not swallow partial-backend errors.

SDK message/query/genesis and CLI integration are still pending. There is no
issuance or proposal-admission path. Keep that status separate from the
independent temporary-LevelDB/race tests.
