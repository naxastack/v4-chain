# Local atomic storage foundation

This is the first D12-T02 storage delivery, NOT a finished scanner, durable
Bitcoin history index, backfill scheduler, certification stream or outbox.
It is not connected to node startup and cannot submit messages or issue assets.

The package reuses the existing SDK-independent `protocol/bitcoin/kv` and
`protocol/bitcoin/leveldb` adapter. That adapter uses one LevelDB WriteBatch with
Sync=true. No database implementation is copied from a reference checkout;
no Cosmos SDK or node app is imported. LevelDB and Snappy use the versions
already selected by the existing project.

`Open` requires an explicit nonzero opaque domain digest, logical budgets and an
absolute clean path without existing symlink components. It binds and audits a
dedicated DB; mismatched configuration, unknown keys or inconsistent record/byte
counts are rejected, not erased or silently rebound. The digest must later be
provided from the approved domain contract; this package does not define a new
V encoding. Metadata JSON is local storage format, not a consensus wire schema.

`Update(expectedRevision, callback)` stages the complete callback and local
revision in one synchronous batch. Old revisions are rejected; ignored write
errors are sticky. Callback rejection rolls back. An uncertain backend write
result disables both reads and writes until Close and a fresh audited Open.
The revision is an optimistic concurrency token, NOT a Bitcoin scan checkpoint
or qualified coverage height. `View` reads one consistent snapshot and returns
owned values. Callbacks must not reenter the store or retain their reader/Tx.

Logical data-byte budgets count application key and value lengths, not LevelDB
WAL, index, compaction or metadata allocation. Batch budgets bound staged
operations/bytes. These are NOT kernel disk quotas, memory isolation, approved
production limits, or a substitute for persistent bounded-volume/ENOSPC tests.

Tests include atomic rollback/reopen, stale concurrent writers, consistent
snapshots, sticky budget errors, uncertain commit then audited reopen, domain
and namespace rejection, and actual test-process termination before/after a
Sync=true commit. This tests process interruption, not sudden host power loss.

Next: define/install the approved fixed-S index and jobs atomically, then add
complete-block/history/fact records, durable queues and separate watermarks;
only after their domain tests should T02 connect continuous node operation.
