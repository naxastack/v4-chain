# Neutrino admission validation

Historical isolated validation only. Deployed nodes must embed BTC Go packages
in one resident dydxprotocold process; this test program is not a deployment
component. Its earlier results do not accept the new in-process architecture.

This isolated module validates the fixed Neutrino commit
`46b0845266c40a4fb6474f6979a6eaa2ca3d0871` before production integration.
It must not use a local replacement of the read-only reference repository.
Run on Ubuntu with the recorded Go toolchain, command-local proxy and official
checksum database. No production funds, naxa services or external Bitcoin peers
are involved. Results and commands belong in `naxa-docs/develop/D12`.

The remote module replacement is intentional: the zero-base pseudo-version
otherwise loses to a transitive `v0.16.2` minimum during module selection.
The replacement still uses the official checksum database and the exact target
source. The parent observer module is not modified.

The tests exercise the upstream no-peer timeout limitation, service shutdown,
owned-child graceful/forced cancellation, database reopen, and full witness block
downloads from two isolated Core peers. `NAXA_CORE_BIN` must point to the directory
containing the previously verified Core 28.1 binaries. Without that variable the
Core integration test explicitly skips; that is not an integration pass.

```sh
GOPROXY=off GOTOOLCHAIN=local NAXA_CORE_BIN=/path/to/verified/bitcoin-28.1/bin \
  /usr/local/go/bin/go test -mod=readonly -v -count=1 -timeout=90s .
```

These are admission probes, not the production helper or Source implementation.
They do not prove hard memory/disk bounds, adversarial forks, complete historical
prevout indexing, T02 crash recovery, or naxa issuance safety. Core RPC is used
only to construct fixtures, check readiness and obtain an independent raw-block
reference; Neutrino downloads via P2P and never falls back to that RPC endpoint.
