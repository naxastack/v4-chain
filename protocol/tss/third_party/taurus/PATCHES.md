# Controlled changes

1. protocols/frost/keygen/round3.go: clone the already jointly generated chain
   code into ordinary and Taproot results. No new randomness or keygen equation.
2. pkg/protocol/handler.go: lock Stop; abort only active handlers, with terminal
   calls idempotent. The embedding driver still owns and serializes SDK calls.
3. pkg/math/polynomial/exponent.go: reject short/oversized/count-mismatched
   encodings before allocation; strict bounded CBOR and point-byte preflight.
   This controlled consumer permits at most 100 coefficients at the library
   boundary and at most four for initial D18 keygen, not unlimited legacy input.
4. protocols/frost/naxa_adapter.go: create one real session while capturing its
   public descriptor. protocols/frost/keygen/naxa_wire.go: bounded preflight using
   native SDK content and curve types, returning only public commitments.
5. naxa_*_test.go: regress missing chain codes, active/terminal Stop and unsafe
   exponent decoding without reconstructing the complete secret scalar.
6. pkg/math/polynomial/naxa_public.go: expose a copied PUBLIC coefficient for
   result checks (including an implicit zero constant). No scalar reconstruction
   or new polynomial arithmetic; the adapter uses existing Sum/Evaluate methods.
7. internal/test/round.go: each of the two errgroup closures gets its own error
   variable. Original keygen/sign subpackage tests raced on their shared outer
   variable. This is a test-only helper, absent from the validation CLI closure;
   no protocol calculation, scheduling guarantees, or test assertions change.

8. D18-T04 extends the existing naxa_adapter descriptor factory to native
   SignTaproot/Refresh, and naxa_wire preflight to the native zero-constant
   Refresh commitment with absent constant-term proof. DKG remains strict and
   separate. No original signing or refresh round equation changes. The local
   core refresh adapter preserves the pre-existing HD chain code rather than
   adopting the native session's independent auxiliary C_l. D17 retains its
   original public SDK dependency while using shared pure derivation.

No curve arithmetic, VSS formula, Schnorr proof, FROST signing, refresh, derivation
or ECDSA protocol is rewritten. Unused protocols are retained for provenance,
not admitted as runtime functionality. New public-message and secret-store
boundaries require their own integration/resource tests before D18 acceptance.
