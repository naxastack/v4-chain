# Historical mainnet retarget material

Retrieved on 2026-10-15 via the public Blockstream Esplora HTTPS API:

- `https://blockstream.info/api/block-height/{height}` resolves the claimed height.
- `https://blockstream.info/api/block/{hash}/header` returns the 80-byte header hex.
- Heights: 30240 and 32245 through 32256 (13 headers).
- Retrieval procedure: `../../fetch-historical-retarget.sh`.
- Raw response hashes and height/hash pairs are preserved in the D10 execution log.

These are Bitcoin protocol header data, not copied Blockstream, THORNode or
Babylon implementation code. Attribution does not assert a license grant for
the API service or its software. No third-party implementation is copied here.
Existing btcd dependencies retain their own license obligations.

The test pins the 30240 and 32256 block hashes, checks the linked last twelve
headers, and uses btcd for PoW, sanity and contextual difficulty/MTP checks.
The literal compact target at 32256 is `0x1d00d86a`, following `0x1d00ffff`.
The epoch endpoint timestamp difference is 1,022,578 seconds.

The height labels and initial anchors are external fixture assumptions, not
authenticated naxa HeaderBase decisions. This sparse set does NOT prove the
missing 30241--32244 continuity, cumulative best chain, historical canonicality,
or an independently corroborated source. The sparse test adapter returns nil
for absent ancestors and must never be used as a production chain store.
Full-history/fork evidence and production anchoring remain separate D10/D11 work.

## Continuous interval supplement (2026-10-15)

`30240-32255.hex` contains 2016 consecutive 80-byte headers, obtained using
`blockchain.block.headers(30240,2016)` from electrum.blockstream.info:50002 over
hostname-verified TLS. SHA256 of the exact hex file (without trailing newline):
`5127c3f906e1c45889e6c81302d1d767396923446c881603c4abe18640f41ecf`.
The recorded response contains count=2016 and 322560 hex characters. The retrieval
connection timed out after receiving a complete response; response shape and
fixture content are checked separately, not treated as a clean transport exit.

Together with the existing 32256 header this supplies 2017 linked headers.
Esplora and Electrum are two interfaces of the same provider, not independent
operators. The start/end hashes additionally match mempool.space height queries,
with responses retained in D10 logs. Neither cross-check replaces PoW or naxa
anchor authorization. The continuous test validates parent linkage and PoW for
every header, context after eleven available parents, including real retarget;
interval work is 8663866783666. The initial anchor/previous epoch remain external
fixture assumptions. Historical mainnet fork choice is not proven by this interval.
