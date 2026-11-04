# Embedded TSS communication core

> License review deferred by the project owner (2026-11-02): continue functional
> development and bounded technical acceptance with the existing dependencies.
> Do not implement the proposed serialization replacement solely for licensing.
> Before release, public distribution or external service, review the complete
> NAXA license (AGPLv3 text plus upstream terms) and all dependency obligations,
> including the unresolved authorization of go.dedis.ch/protobuf v1.0.11.
> Deferral is not a compatibility finding or release approval. Keep all notices.
> The release checklist is recorded in naxa-docs D18/06 section 7 (L01-L05).

This independent Go module implements D18-T02: public ceremony manifests,
network identities, bounded signed envelopes, restricted subscriptions,
all-participant echo certificates, durable public session journals and an
owned TCP/Noise/yamux worker lifecycle. It has no Cosmos, CometBFT or NAXA
application dependency. It is a library, not a resident node sidecar.

The D18-T03 controlled SDK, bounded envelope, certified DKG
driver, encrypted local root store and all-member activation/recovery are
implemented. Independent network workers have completed 2/3, 3/3, 2/4 and 3/4
initial DKG. Fault/resource and dual-toolchain acceptance is tracked
in D18/04, not inferred from the normal path. NewWorker is Probe-only;
NewDKGWorker owns initial DKG with 2-4 members. D18-T04 adds public BIP32/Taproot
derivation, single-share signing, certified native Refresh and controlled Kyber
Reshare, durable one-use signing sessions and certified epoch activation.
NewSigningWorker and NewMaintenanceWorker load only their own local material.
Old and new committees are each limited to four members (their union to eight).
D17's central fixture is not imported. Signing requires a bounded, canonical
public PaymentRequest and a matching locally recomputed Taproot DEFAULT digest
before session reservation and native nonce generation. The shared payment code
is also used by D17 through compatibility wrappers. Bitcoin Core funding and
broadcast remain T05; offline script execution is not proof of an unspent UTXO
or NAXA business authorization. Technical acceptance is tracked in D18/06.

Current signing and maintenance state must use LoadCurrent/CurrentStatus.
The initial LoadActive/Status/Activate APIs reject a maintained root, preventing
an old initial certificate from silently restoring epoch 1. Unknown maintenance
stays blocked until its original complete certificate is recovered. Retirement
is enforced by this program, not cryptographic revocation of old sufficient shares.

## Packages

| Package | Responsibility |
|---|---|
| manifest | Validated public identities/roles/addresses, canonical context digest and limits. |
| wire | 118-byte fixed header, Ed25519 envelope, pre-allocation authorization and bounded proof parsing. |
| session | Immutable subscriptions, atomic physical-frame budgets, logical deduplication, cancellable queues and verified echo certificates. |
| store | Linux directory-capability I/O, exclusive local Ed25519 identity, atomic public output and synchronous bbolt journal. |
| transport/libp2p | Manifest-only literal loopback TCP, Noise/yamux, no DNS/default transport fallback, bounded startup retry and joined shutdown. |
| runtime | One owner per probe/DKG/sign/maintenance session, public progress, durable activation, joined cleanup and terminal journal update. |
| dkg | Signed authentication descriptors, canonical public roots, all-member prepared votes and bounded activation certificates. |
| keystore | Per-home wrapping key, authenticated encrypted auth/share records, durable prepare/vote/activation and fail-closed local recovery. |
| ports | Reserved higher-level protocol interface; concrete initial DKG lifecycle lives in runtime. |
| sdk/taurus | Controlled SDK factory, strict codec, bounded logical dedup, certified broadcast bridge and public-polynomial result validation. |
| bitcoin | Shared nonhardened BIP32/Taproot public derivation and exactly one local-share transformation. |
| maintenance | Bounded public epoch histories, original prepared signatures, root/chain/address continuity and activation validation. |
| maintenance/kyber | Controlled suite conversion, mature encrypted resharing, fixed dealer cohort and original broadcast certificate gate. |
| third_party/taurus | Fixed public SDK source with Apache-2.0 LICENCE, provenance, bounded decode/lifecycle/chain-code patches and focused tests. |
| third_party/kyber, third_party/chainlinksecp | Fixed, licensed controlled maintenance copies; explicit zero encoding and identity/error checks, not a new curve implementation. |

The independent CLI/coordinator and multi-process tests live in
`../tools/tssnetworkvalidation`. Dependency direction is tools -> core only.
`internal/testkit` is used only by tests; it never enters the CLI dependency tree.

## Contract and security boundaries

Go 1.23.6 remains the declared minimum; explicitly test it and Go 1.26.6 with
`GOWORK=off GOTOOLCHAIN=local GOPROXY=off GOFLAGS=-mod=readonly` after verified
cache preparation. Public libp2p v0.41.1 and bbolt v1.4.3 remain fixed. There is
no local reference checkout replacement. Core and network-tool modules explicitly
point Taurus/Kyber/the maintenance suite at repository-owned controlled copies,
never a downloaded reference worktree or modified module cache. D17 uses shared
pure derivation but retains its original public Taurus SDK. Allowed changes are documented in
SOURCE.md and PATCHES.md; no cryptographic equation or group algorithm is rewritten.

Each worker generates/loads only its own network identity and DKG secrets in an owned 0700
home. Files are 0600 and opened relative to no-follow directory descriptors.
Public output is fsynced and atomically published with RENAME_NOREPLACE.
The coordinator reads public files only. Same-UID processes are NOT a hardware
or multi-operator security boundary. The wrapping key beside the database is a
validation-store safeguard, not production KMS or protection against same-UID
compromise. No full root secret is reconstructed or delivered to the coordinator.

Frames bind network/session/manifest, sender/recipient, kind, phase and sequence.
Header/preflight checks precede payload allocation. Failed reads consume their
reservation; physical retries are charged, while logical delivery is once.
Private payloads stay in RAM and never enter public echo/journal/report data.
Certificates verify the ORIGINAL statement and EVERY participant's original
echo, not merely a forwarder's outer signature. Missing/equivocating peers can
halt progress: no Byzantine-liveness or formal reliable-broadcast proof is claimed.

The public journal commits an echo digest before signing, rejects active and
terminal session reuse, and interrupts active sessions after restart. It does
not detect rollback of an entire old filesystem backup. Unknown/corrupt formats
fail closed; no automatic database deletion or replacement occurs.

`Run` reports public ready only after local proof/delivery/send conditions hold.
It remains alive until the owner cancels; deadline expiry still fails. Ready is
not final success. The tool stops workers after its ALL-ready lifecycle barrier,
then checks each final result AFTER owned task/host/journal cleanup. The barrier
does not verify cryptographic messages on behalf of workers.

Only literal loopback addresses are admitted. A non-nil rejecting DNS resolver
is essential: libp2p may resolve peerstore addresses before the address gater.
Startup clears upstream dial backoff only for fixed manifest targets, for at
most 100 rate-limited attempts inside the original five-second deadline.
There is no DHT, mDNS, relay, public bootstrap, NAT mapping, TLS or HTTP service.

Raw vulnerability scans still contain findings. D18/02 and the T02 execution
record document source/configuration/input applicability, not suppression or
production certification. Fixed PKIX-schema exclusions do not exempt arbitrary
ASN.1, certificate or HTTP inputs. Changed inputs, dependencies and D19 node
embedding require a fresh review. Old-Go compatibility is not deployment approval.

## Verification

```sh
go test -mod=readonly -count=1 ./...
NAXA_TSS_P2P_ADMISSION=1 NAXA_TSS_P2P_INTEGRATION=1 \
  go test -mod=readonly -race -count=1 ./...
go vet -mod=readonly ./...
go mod verify
```

Use explicit Go paths/environment as above for each toolchain. Default tests
skip explicit loopback network cases; a skip is not acceptance evidence.
Fuzz targets are `FuzzFrameHeader` (including a real signed seed) and
`FuzzManifestDecode`. Multi-process 3/4/10-member, cancellation, wrong identity
and crash/restart evidence belongs to the separate tool module.

THORChain provenance/differences and MIT permission notice are retained in
`third_party/thornode`. MPL-2.0 dependencies such as yamux and HashiCorp LRU
retain their notice/source-availability obligations at distribution. This is
not a production release license bundle or security audit.
