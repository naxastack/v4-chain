# Merkle verification comparison source

Source: https://github.com/summa-tx/bitcoin-spv
Commit: fb2a61e7a941d421ae833789d97ed10d2ad79cfe
File: golang/btcspv/bitcoin_spv.go, VerifyHash256Merkle
Go module: github.com/summa-tx/bitcoin-spv/golang
Version: v1.4.1-0.20210626042010-fb2a61e7a941
Module sum: h1:tF4YiAqTAKXo7lpJR3oVUYyyJtnGvHYQAXGXEjbeRoc=
GoMod sum: h1:8VS5yAT8po0RU1YM86UIr1klFm0/JBf5bZHL0eHpYLs=
Original file SHA256: 4ed131f47d883fcd36c333420b49d775dfd7b3ee5ff98c26c583f7418a4721a0

The module LICENSE is Apache-2.0 and is copied unchanged as LICENSE.txt.
The fixed Babylon btcutils.go cites this original function; no Babylon code
is copied here. Summa is downloaded for source inspection, not added to go.mod:
the full package imports Cosmos SDK 0.35.0 and incompatible domain types.

merkle_test.go adapts the traversal for test-only comparison: replace digest
types and the concatenation hash with btcd chainhash/HashMerkleBranches. Candidate
shape guards additionally handle zero siblings, cap depth and reject leftover
high index bits. No cryptographic hashing algorithm is reimplemented.

The original implementation's index warning remains essential. Odd-leaf
duplication permits adjacent position aliases even with shape guards. The tests
document that limitation; they do not implement a production SPV verifier or
claim a vulnerability in deployed Babylon/Summa systems.
