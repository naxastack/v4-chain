# Observed identity and positions

Permanent output identity is `genesis + txid + vout`; it contains the immutable
script/value, not an account balance or mint marker. Position proofs and spend
positions are immutable separate records. Current output/spend pointers are
resolved against selected history in the same DB snapshot; orphan pointers never
grant current usability. A reappearing output adds a position, not a second right.

Stage runs inside the source fact/task transaction. It reuses complete-block
decoding and proof construction from scan, checks every supplied actual position,
and verifies event scripts/values/prevouts against those transactions. It rejects
ambiguous positions and conflicting currently selected output/spend links.
Lookup also checks pointer-to-transaction content. There is no Bitcoin script or
full UTXO consensus validation, chain qualification, issuer or bank dependency.

Reorg changes selected history atomically with business cursors/queue invalidation.
Old identities/proofs/spends remain; Lookup then excludes orphan positions without
deleting evidence. The local recovery fence blocks current lookup/production.
Tests use structural synthetic blocks, not PoW/UTXO-valid acceptance evidence.
