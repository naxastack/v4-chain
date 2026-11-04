# Controlled Neutrino adaptation

This is naxa-owned code inside v4-chain, NOT the read-only
`naxastack/neutrino` reference checkout. No build or test may replace, symlink or
otherwise load code from that checkout. This copy was obtained from the public
checksum-verified Go module, not from the reference working tree.

- Source: https://github.com/lightninglabs/neutrino/tree/v0.17.1
- Module: `github.com/lightninglabs/neutrino v0.17.1`
- Module sum: `h1:lNhgq7ix/N81R6oATroP/kHMzH1qzVVF2dEGcTlN2t4=`
- License: upstream MIT, retained verbatim in LICENSE.
- Pristine 93-file import: v4-chain commit
  `beb67b268d0cdd2e71a7c9301d99872a57170292`.
- Original file hashes: UPSTREAM.sha256. Tests and compressed public fixtures
  are retained to run the upstream regression suite.

Two pre-existing trailing spaces in upstream Makefile:15 and README.md:32 are
intentionally preserved in the pristine import rather than silently edited.
They are not new patch whitespace defects.

## Patch boundary

Only two upstream Go files change, with five added Go files:

1. `headerfs/store.go`: idempotent close state; close a newly opened file on
   index-construction failure; close partially constructed block/filter stores
   on later constructor errors.
2. `neutrino.go`: release constructed stores on service-construction errors;
   start the non-blocking connection manager synchronously so its WaitGroup is
   initialized before shutdown can wait.
3. `headerfs/lifecycle_naxa.go`: explicit, synchronized, idempotent flat-file
   Close. Close still runs if Sync fails.
4. `lifecycle_naxa.go`: CloseHeaderStores, called only after Stop and joining
   external callers; wait for the connection manager, close files, leave the
   caller-owned walletdb to its owner.
5. `headerfs/lifecycle_naxa_test.go`: concurrent/idempotent close and injected
   Sync-failure coverage.
6. `readiness_naxa.go`: conservative local readiness combines the existing
   IsCurrent check with a connected, handshaken sync peer; no new peer queries,
   goroutines or header validation logic. Upstream IsCurrent alone can accept
   no sync peer. Readiness is not authenticated naxa health or global consensus.
7. `readiness_naxa_test.go`: nil/uninitialized, absent sync peer and stopped
   service must not be considered ready. Live peer acceptance is separate.

PATCHED.sha256 records these seven exact files. The backend's source-integrity
test verifies all original/modified hashes, rejects unreviewed additional files
and refuses symlink source trees. Review new patches separately; do not
reformat unrelated upstream files or edit the public Go module cache.

The full module snapshot is required by Go's module replacement granularity
and upstream internal imports; it does NOT mean naxa deploys another program or
uses wallet/signing features. Only the source/backend API is bound. The node
lifecycle binding remains a separate D12-T01-C acceptance gate.

## Selection and validation limits

v0.17.1 retains legacy btcd APIs and includes query idle-timeout and
header/import/index improvements absent in v0.16.2. v0.18.0/46b0845 requires
btcd/v2 migration, not an automatic SDK-wide upgrade. This is a bounded regtest
technical baseline, not a claim to backport every later change or an audit.

The adapter requires explicit kernel-limited storage, joins cancellation and
closes its DB after headers. D12 validation uses isolated Go 1.26.9; the host's
Go installation and global Go configuration are not changed. Vulnerability
scanning and the full stage matrix are separate from source integrity. No
real-funds, mainnet, HD/TSS, withdrawal or release approval is implied.
