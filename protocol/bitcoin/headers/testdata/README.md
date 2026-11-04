# Fixed public Bitcoin header fixture

`mainnet-genesis-32256.bin.gz` contains 32257 consecutive 80-byte mainnet block
headers, heights 0 through 32256. No transactions, wallet keys or credentials are
included. It is public blockchain data, not copied Babylon or THORNode code.

- Retrieved 2026-10-16 from `electrum.blockstream.info:50002`, hostname-verified TLS,
  via `blockchain.block.headers` requests of at most 2016 headers.
- Genesis hash: `000000000019d6689c085ae165831e934ff763ae46a2a6c172b3f1b60a8ce26f`.
- End hash: `000000004f2886a170adb7204cb0c7a824217dd24d11a74423d564c4e0904967`.
- Uncompressed SHA256: `ade4a0714414cae17b4c91e0a6485db80bdaa1fd1cfa6bbc0cb5aa761551aaba`.
- Compressed SHA256: `d8df21a0aa504fb7f9ffbcecf86ba32b34e3007d86d51348762fab3411aecd13`.
- Raw length: 2580560 bytes; compressed length: 2306582 bytes; deterministic gzip
  timestamp 0. The test checks compressed hash and bounds decompression length.

Heights 30240..32255 and the final header match the already frozen D10 interval
and independently fetched final header. The test additionally validates parent
linkage, PoW, difficulty, MTP and cumulative work from genesis using the actual
core, including the real difficulty increase to `0x1d00d86a`, and fully restores
the resulting snapshot. Endpoint/TLS and linkage alone are not the validation.

The retrieval script and original source log are retained in naxa-docs
develop/D11/tmp/d11-fetch-mainnet.py.txt and d11-mainnet-source.log.txt. Network
access is not needed for tests; changing this fixture requires explicit source
and digest review. It does not authorize runtime mainnet access or real assets.
