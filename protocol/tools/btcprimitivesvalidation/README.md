# BTC primitive API validation

Isolated D10-T02 compatibility tests, not the production light client or SPV
verifier. Only existing btcd APIs are called; Bitcoin consensus is not reimplemented.
No Cosmos SDK, naxa application, THORNode or Babylon module is imported.

After downloading and verifying the fixed dependencies, run on Ubuntu:

    export BTCD_TESTDATA="$(go list -m -f '{{.Dir}}' github.com/btcsuite/btcd)/blockchain/testdata"
    GOMAXPROCS=2 go test -mod=readonly -count=1 -v ./...
    go mod verify

The input is btcd v0.24.2 blockchain/testdata/blk_0_to_14131.dat, obtained through
the checksum-verified module archive. Its full SHA256 is fixed in the test.
The fixture stays in the Go module cache, not in the reference repositories.
Framing follows the upstream test fixture format (MainNet magic, little-endian
length, serialized block); this loader checks complete reads and bounds.
The fixed 16 MiB file has zero padding after its 14,132 blocks; only an all-zero
tail after that exact count is accepted. This is a fixture format exception,
not permission for a network parser to silently skip malformed frames.
The original btcd API fixtures copied no upstream Go source. Later test-only
Summa traversal extraction is separately attributed below under Apache-2.0.
btcd code/data remain subject to the ISC license shipped with its module;
preserve that notice if extracting them later.

Tests exercise historical parent links, per-header claimed-target PoW, integer
work accumulation, full-transaction Merkle roots, invalid target, truncated data
and a modified transaction. Early-mainnet constant difficulty is NOT proof of
retarget correctness. Full-block root calculation is NOT a general transaction
position/Merkle-branch verifier. Missing tests still include nontrivial branch
positions, difficulty changes, contextual timestamps, fork selection/reorg and
naxa consensus integration. No bank issuance or custody is tested.

The RPC API smoke test uses rpcclient against a local httptest server, exercising
GetBlockHash, GetBlock and GetRawTransaction codecs with integer output values.
The mock returns the genesis coinbase only as a codec fixture; it does not imply
that Bitcoin Core can retrieve that transaction through getrawtransaction.
Live Core configuration, txindex/pruning/history availability and authentication
remain integration work. The isolated btcec/v2 selection is 2.3.2, matching the
chain's effective replace; other transitive versions are recorded in go.mod and
are not claimed to match the whole production graph.

Header context compatibility fixtures additionally adapt the public btcd
HeaderCtx, ChainCtx and MedianTimeSource interfaces. They call the existing
CheckBlockHeaderContext and CheckBlockHeaderSanity, not a copied retarget
implementation. Synthetic two-week, half/double, min/max-clamp and PoW-limit
vectors use literal expected targets; they are not historical difficulty-change
evidence. Historical headers also pass contextual checks, but their bits remain
constant. Missing ancestry, obsolete versions, MTP equality, fixed future-time
boundaries and timestamp precision are exercised separately.

Context tests use BFNone; the separate skipCheckpoint argument skips only btcd's
hard-coded checkpoint policy in these fixtures. They do not validate naxa's
HeaderBase/ScanAnchor authorization, parent-hash lookup, fork-choice/storage or
timestamp-source injection in the SDK adapter. A production path must combine
sanity/PoW, parent/context and naxa's anchor/safety rules. Genesis is an explicit
anchor: CheckBlockHeaderContext requires a non-nil previous context and is not
an API for validating that initial anchor. No real difficulty-change fixture,
general Merkle-branch verifier or production module is implemented here.

Merkle comparison tests now extract only the Apache-2.0 Summa traversal cited
by Babylon, at the fixed commit documented in testdata/summa/UPSTREAM.md. They
use btcd hashing/tree fixtures without importing Summa's old Cosmos SDK module.
Historical three-transaction branches and modified leaf/root/sibling/levels,
orientation, depth and high-index guards are tested. The candidate helper lives
only in a _test.go file and verifies hash membership, not exact position.
In particular, both index 2 and 3 pass the last leaf's proof for an odd tree.
Actual transaction position/order still requires the specified independent
full-scan coverage certification or another reviewed commitment mechanism;
SPV admission alone must not grant coverage, ordering authority or mint rights.

Raw-transaction boundary fixtures first establish failures with Deserialize
alone, then apply an exact-consumption check, the phase-one 100 KiB cap and
btcd CheckTransactionSanity. Negative outputs, over-supply values, oversized and
trailing data are rejected; integer outputs and a structurally sane 64-byte
fixture remain decodable. These checks do not execute scripts or validate UTXOs.
Witness-only changes keep txid/Merkle inclusion unchanged while changing wtxid;
proof validity must not be advertised as witness signature validation.

A synthetic 64-byte transaction illustrates the node/leaf hash domain boundary:
its txid also equals hashing its two 32-byte halves as Merkle nodes. The synthetic
root is not a mined header or a demonstrated real-chain forgery. Neither exact
decoding nor sanity plus root matching authenticates unique leaf position.
No blanket 64-byte-transaction rejection or production admission policy is
introduced. Coverage binding and the production transaction-leaf policy still
require explicit design and integration tests.

Historical retarget material now supplements the synthetic tests. Thirteen
mainnet headers at 30240 and 32245--32256 exercise btcd's actual difficulty
transition to 0x1d00d86a, PoW, linked MTP parents and incorrect target/time
rejection. See testdata/mainnet-retarget/UPSTREAM.md for acquisition, trust and
coverage limits. The sparse test adapter does not fabricate missing ancestors;
this is not full epoch continuity, authenticated anchoring, historical fork
selection or a production light client. Earlier missing-test descriptions above
are historical boundaries; this addition closes only the stated retarget subset.

D10 closeout adds the full 30240--32256 interval and Core-generated valid-PoW
regtest forks. See the interval UPSTREAM notice and testdata/regtest-fork.json.
The latter has a common anchor, branch A of three headers, branch B of five,
and equal-work prefixes. Core's real reconsider/invalidate scenario established
shorter-branch loss and longer-branch selection; the offline fixture checks
parent links, PoW and work, not a newly written naxa fork selector.

The explicit `D10_LIVE_CORE=1` test exercises rpcclient against the prepared Core
at 127.0.0.1:18443 using its private runtime cookie. It checks regtest genesis,
full block and txindex-backed raw-transaction APIs without logging credentials.
Default offline runs skip this integration test and must not count it as passed.
Production header storage/choice and coverage/issuer remain later-stage work.
