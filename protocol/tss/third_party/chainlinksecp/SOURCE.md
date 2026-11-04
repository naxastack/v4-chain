# Controlled secp256k1 suite: source and validation boundary

Upstream: github.com/smartcontractkit/chainlink-common/keystore v1.3.0.
Module sum: h1:V05Rp9/dTc4Wyipsk1EYnW3riZyjDVKmhz3769JpnHU=
Module go.mod sum: h1:vHV8BGm6TN7jBbMsWxq1Hqm3HbCtYFwzvKS0CCczxG8=
Files: corekeys/vrfkey/secp256k1/{curve,field,point,scalar,suite}.go.
The six original_*_test.go files are byte-for-byte copies of the upstream
crypto/curve/field/point/scalar/suite test files. LICENSE is retained in full.
Do not claim that this tag was independently mapped to commit 7f86d7...;
that mapping has not been verified. Module sumdb verification is the source pin.

This separately testable controlled suite is selected by the TSS core and
network tool for maintenance. Its Go minimum remains 1.23.6. It does not import NAXA
business services. The upstream whole-module Go requirement is not inherited
by copying this explicitly bounded subset. No reference repository or module
cache was edited. Preserve upstream non-constant-time and unaudited warnings.

## Allowed original-file changes

- point.go: encode identity as exactly Zero33; canonical and atomic decoding;
  preserve finite X32||parity encoding and historical invalid-sign error;
  report stream short writes. No group-operation algorithms changed.
- scalar.go: remove unused Ethereum ScalarToHash/import; reject noncanonical
  binary scalars >= group order, without changing SetBytes hash reduction.
- curve.go, field.go, suite.go: unchanged.

Zero33 follows the explicit identity representation used by ZenGo-X/curv:
https://github.com/ZenGo-X/curv/blob/master/src/elliptic/curves/secp256_k1.rs
This is a design reference, not copied Rust code or an inherited audit.
Finite encodings differ between libraries. This maintenance-only format is
not Bitcoin public-key encoding and is not BIP340 signature encoding.

## Safety boundary

Identity coefficients are allowed; identity authentication keys, DH keys and
Schnorr nonce points are not. The accompanying controlled Kyber guards must
not be dropped. T03 root and verification-share admission still rejects
identity. A codec-only intermediate state failed the guard tests and was
explicitly not admitted. The full suite is not a production security approval.

Kyber random.Int samples strictly positive integers. Do not claim that this
suite's sampled VSS coefficients can directly be zero. Valid zero coefficients
can instead result from public-polynomial interpolation/cancellation. The
protocol test includes a deterministic, TEST-ONLY cancellation example and
must never be used as wallet entropy. It does not reconstruct a wallet root.

Run from this directory with GOWORK=off, GOTOOLCHAIN=local, GOFLAGS=-mod=readonly:
go test -race -count=1 ./... go.dedis.ch/kyber/v3/share/vss/pedersen go.dedis.ch/kyber/v3/share/dkg/pedersen go.dedis.ch/kyber/v3/sign/schnorr
go vet ./... go.dedis.ch/kyber/v3/share/vss/pedersen go.dedis.ch/kyber/v3/share/dkg/pedersen go.dedis.ch/kyber/v3/sign/schnorr
go mod verify

Local replacements are NOT authenticated by go mod verify. Check the original
file manifest and allowed diffs separately. Independent-worker signing,
epoch activation/recovery evidence is tracked in D18/06. Real regtest payments
remain T05; suite tests alone do not establish end-to-end technical acceptance.

The project owner deferred unresolved dependency-license compatibility to a
pre-release audit, without changing this suite or approving public distribution.
Retain this source record and the complete license notices.
