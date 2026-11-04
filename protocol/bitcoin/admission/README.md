# Local Bitcoin proposal admission

This SDK-independent package implements a local-only proposal decision. It
imports neither observer nor networking/storage packages. Immutable snapshots
are constructed privately, published with a lifecycle generation and checked
against the committed accepted-header view, a ten-second monotonic TTL and
exact actual non-witness transaction bindings. Missing data rejects a proposal;
it never rewrites chain qualification or balances. Ordinary blocks need no BTC
snapshot. A committed block must replay without consulting this package's local
publication.

`BindCompleteBlock` reuses btcd wire decoding and Merkle branch hashing to check
the actual leaf index and contents. It rejects duplicate txids and mutated trees;
it does not validate Bitcoin scripts, witnesses or global UTXO/unspent status.
`CheckLocalBTCAdmission` returns bounded copied diagnostics, not a certificate.

Run `go test -race ./admission` from the parent Bitcoin module. Full-node voting,
replay and shared financial regressions require separate integration acceptance.
