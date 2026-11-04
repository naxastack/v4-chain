# Controlled Kyber source

Upstream: go.dedis.ch/kyber/v3 v3.1.0.
Module sum: h1:ghu+kiRgM5JyD9TJ0hTIxTLQlJBR/ehjWvWwYW3XsC0=
go.mod sum: h1:kXy7p3STAurkADD+/aZcsznZGKVHEqbtmdIzvPfrs1U=
The complete module is copied; LICENSE (MPL v2 or later notice) is retained.
This directory, not the original cache or read-only references, owns changes.

## Allowed original-file changes

- share/vss/pedersen/vss.go: reject identity/zero authentication and verifier
  keys; reject zero ephemeral DH secret/key and received identity DH; propagate
  ephemeral encoding errors and sessionID point/write errors.
- sign/schnorr/schnorr.go: reject zero authentication secret/nonce and identity
  public/nonce points. Group operations and Schnorr equations are unchanged.

Added share/vss/pedersen/naxa_encoding_test.go injects encoding failures and
tests zero-coefficient position binding. Original upstream tests are retained.
No other original file is intentionally modified. The unused deriveH helper
is not claimed fixed; unrelated Kyber protocols are not declared audited.

Upstream docs/ and .github/workflows/ contain trailing whitespace (and one
extra EOF blank line). These originals remain byte-for-byte intact rather
than silently expanding the patch allowlist. Default git diff --check reports
those inherited lines on initial import; separately check all other paths and
compare the excluded upstream files against ORIGINAL_SHA256.txt.

Original upstream protocol tests include their own synthetic reconstruction
fixtures. They are regression tests, not the application's distributed path.
The added NAXA resharing harness does not reconstruct a complete wallet root.

Validation uses ../chainlinksecp as the consumer, so its locked build list
supplies tested dependency versions. Running this old module's own go.mod
independently may select different historical dependencies and is not the
recorded consumer validation. Core/tool consumers must add their own explicit
replace if/when this candidate is admitted; transitive replace is not inherited.

Retain file-level source/patch notices and review MPL distribution obligations
before production release. This is isolated compatibility validation, not
approval for production custody, threshold-policy choices or old-share revocation.
