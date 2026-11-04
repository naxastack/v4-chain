# Ordered, durable submission port

One node coordinator owns one Queue for its observer account. Producers stage
items inside their own store.Update transaction; ProcessOne is serialized across
goroutines on that Queue. Do not create competing Queue consumers for an account.

Kinds are Header, TxEvidence, CoverageBatch, ReportCoverage and ReportHealth.
Receipt identities are kind-specific, never a blanket not-Credited outpoint test.
The D13 Transport must enforce current epoch/domain/canonicality, prerequisite
evidence, parent qualification and report authorization. No transport means no
submission. Temporary not-ready conditions retry; only an authoritative obsolete
decision may return ErrObsolete to retain and stop the item.

Every send first queries the exact receipt identity. Lost responses leave work
pending; the next attempt queries again. Errors persist a bounded randomized
backoff; ProcessOne itself never sleeps. The caller supplies a bounded context
and joins the actual transport when cancelling. Receipts are persisted before
the queue head advances. A failed receipt commit requires querying again.

Entries, payloads and receipts are retained. The 4096-entry archive and logical
store/batch budgets are conservative isolated implementation bounds, not approved
production capacity. Reaching a bound pauses producers; it never drops evidence
or clears the queue. Kernel storage quotas and actual ENOSPC tests remain separate.

Reorg invalidation also severs current usability of acknowledged entries, retaining
their receipt bytes in immutable per-sequence receipt logs. A position which later
reappears may be staged again, but must query a fresh current receipt; an orphan's
cached acknowledgement never authorizes it. The local recovery fence blocks new
processing. Old prototype stores without required receipt archives fail audit;
the queue does not erase/migrate them or silently recreate successful status.

No SDK transaction encoding, signing or real transport is implemented in this
package. Test receipts are explicit fixtures, not proof of chain qualification.
