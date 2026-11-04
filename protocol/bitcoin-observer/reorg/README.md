# Coordinated local recovery

Recover accepts a captured tip from the verified P2P header port and a persisted
fixed D11 registry snapshot from the synchronized local node. Their accepted
point must align. A transient source error or racing selection waits/retries;
it never rewrites checkpoints from a peer-advertised height or arbitrary RPC.

A bounded common-ancestor search stages history rewind, current address tasks,
candidate suffix, queue invalidation and the recovery event in ONE Sync=true
transaction. Immutable raw blocks, facts, candidates and receipt logs survive.
Current fact references are filtered by that selected history immediately.
Still-current candidate prefixes are candidates only: D13 must independently
check actual parent qualification, current epoch and canonical prerequisites.

No ancestor, anchor crossing, depth exhaustion or persistent audit failure saves
CoverageUnknown plus a local recovery fence. It is not on-chain SafetyState.
There is no automatic clear, funds rollback, marker deletion or dispute reset.
beforeCommit is an unexported test fault hook, not a deployment bypass.

Tests cover same-output new-block position, old-proof/receipt retention, late
transaction failure, D11/P2P misalignment, temporary unavailability, depth fence
and real DB close/reopen. Synthetic blocks/fake receipts do not prove PoW, live
P2P selection, actual SDK acceptance or host power-loss durability. Full node and
resource integration remain D12-T02 work; this package is not wired to startup.
