# Candidate assembly, not qualification

The worker independently re-decodes complete cached blocks, checks them against
durable backfill facts and uses the unchanged D10 canonical Scope/Manifest codec.
The local stream key is the protocol's first anchor scope ID (which binds every
V field), not a newly invented V wire encoding. An assembled predecessor is only
a candidate dependency. D13 must check actual parent qualification before send.

Candidate bytes, kind-specific outbox work and assembly progress share one
synchronous transaction. Epoch/registry changes start at the anchor; old jobs,
queue payloads and receipts remain for audit. Shared header/transaction evidence
has no stream domain and is deduplicated by its actual position identity.

The source envelopes are local queue records, not new SDK message definitions.
There is no signer, wallet, mint authority or chain transport implementation here.
Report identity must match the queue account. Epoch/qualification authority is
provided by the eventual synchronized node adapter, never by this assembler.

Tests include D10 golden compatibility (internal/canonical), epoch replacement,
multi-user 13-output/input manifests, isolated unregistered outputs, shared
prevout proofs and batch rollback. Structural synthetic blocks and explicit fake
transport receipts are not Bitcoin consensus or naxa chain acceptance evidence.

Cross-business rewind is now staged by reorg.Coordinator, and facts preserves
output identity separately from current-position references. Their synthetic
atomic/reopen tests do not replace actual P2P or node recovery acceptance.
Still required by D12-T02: currentness/health wiring, continuous node operation
and actual P2P/crash/resource integration. This package is not wired to startup.
