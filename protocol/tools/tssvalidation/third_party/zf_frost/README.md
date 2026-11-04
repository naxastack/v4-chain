# ZF FROST RTS provenance

The Go computations in `../../internal/repair/repair.go` are translated and
adapted from ZcashFoundation/frost commit
`0966bd1529aa062ad3b621af99e277f976b1c0f0` under Apache-2.0.

| Source | Function start | SHA256 of source file |
| --- | --- | --- |
| frost-core/src/lib.rs | compute_lagrange_coefficient:295 | 4f0c2b9fc7c33a1ad5261c9591b174f0da2c5b86ea6f23938d0df53e196c0e09 |
| frost-core/src/keys/repairable.rs | repair_share_part1:113, compute_last_random_value:139, repair_share_part2:175, repair_share_part3:194 | d71a74d06c38d007e165fe7dd4d733a785627691307380263435a3dc8d96b6b6 |

Changes: Rust field operations use Taurus public scalar/point APIs; target zero
is forbidden; helpers and receiver/session bindings are checked; the recovered
share is checked against its expected public point. This port has not inherited
upstream audit coverage. No Rust runtime or local reference repository is used.

The upstream license notice and full Apache-2.0 terms accompany this file.
The fixed upstream tree had no NOTICE file. Existing repository licensing is
unchanged; no claim is made about complete distribution/legal clearance.
