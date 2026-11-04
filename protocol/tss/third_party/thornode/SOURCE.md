# THORChain source and adaptation record

Reference repository: https://gitlab.com/thorchain/thornode
Fixed commit: `b08d81f79275093b0fcb753e0d68ff1c16c51cb8`.
Only fixed Git objects were read. The local reference worktree is not imported,
replaced, built, formatted or modified by this implementation.

| Upstream path | Git blob | Local use |
|---|---|---|
| bifrost/p2p/message_id_subscriber.go | 10debc13d51a765ba2591a5ddc8a0e8774cf3835 | Adapted mutex-protected per-peer/session budget reservation, overflow-safe subtraction, separate read recheck, bounded cancellable delivery in session/router.go. |
| bifrost/p2p/message_id_subscriber_test.go | bea3095ab37018f48e53ba78295d69f0caa1cd55 | Test intent: restricted peers, cumulative budgets and unsubscribe/backpressure, mapped to session/router_test.go. |
| bifrost/p2p/stream_helper.go | 4d2e1a16d6885c150ce8641916cdeb74e1c8c0b7 | Design reference for bounded reads and stream lifecycle, not a copied legacy transport. |
| bifrost/tss/go-tss/tss/frost_signed_transcript.go | 3b7e383d19194d27cf607262d06a07a04b1d4eb0 | Design reference for separately signed statements and echoes. |
| bifrost/tss/go-tss/tss/frost_transcript_verify.go | c54d2d43abfe035db20cd0586f77666ff5d6850b | Design reference for target digest consistency, authenticated votes and conflicting-view rejection. |
| LICENSE | 7980d50275fbe43f0d99e4723c2c8ccbdc73030c | Exact MIT permission notice retained beside this file. |

## Deliberate changes

- No CometBFT, Cosmos, legacy bech32 public keys, THORChain business types or
  legacy go-tss packages enter this module. Public libp2p is a normal fixed Go
  dependency, not copied reference code.
- Authorization is an immutable naxa manifest, including network/session,
  old/new committees, roles, route slots, epochs, addresses and resource bounds.
  Empty authorization never means allow-everyone. An active subscription is
  not silently replaced, and a stale read permit cannot target a new one.
- The wire format, domain separation and bounded embedded certificate codec
  are naxa-specific implementation of the approved D18 contract, not upstream
  wire compatibility. Private data is never broadcast or persisted in public
  journal rows. Physical retransmissions are charged; logical delivery is once.
- Certificates require ALL actual participants. The reference's transcript
  confirmation quorum is not copied as a 2/3 or TSS signing threshold.
- Echo digests are committed through bbolt before signing. Restart interrupts
  active sessions and never resumes old messages. This does not solve rollback
  of an entire old backup, Byzantine liveness, BTC custody or secret storage.

Tests map these changes to forged/truncated/missing/duplicate echo proof,
equivocation, write failure before signing, private-recipient isolation,
pre-allocation rejection, cumulative quotas and cancellation/restart cases.
No upstream security audit is claimed for the adaptations.
