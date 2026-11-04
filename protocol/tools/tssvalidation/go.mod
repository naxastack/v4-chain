module naxa.local/tssvalidation

go 1.23.6

require (
	github.com/btcsuite/btcd v0.24.2
	github.com/btcsuite/btcd/btcec/v2 v2.3.4
	github.com/btcsuite/btcd/btcutil v1.1.5
	github.com/fxamacker/cbor/v2 v2.4.0
	github.com/taurusgroup/multi-party-sig v0.7.0-alpha-2025-01-28.0.20250821132310-d489e309bba4
)

require (
	github.com/btcsuite/btcd/chaincfg/chainhash v1.1.0
	github.com/btcsuite/btclog v0.0.0-20170628155309-84c8d2346e9f // indirect
	github.com/cronokirby/saferith v0.33.0 // indirect
	github.com/decred/dcrd/crypto/blake256 v1.1.0 // indirect
	github.com/decred/dcrd/dcrec/secp256k1/v4 v4.4.0 // indirect
	github.com/dydxprotocol/v4-chain/protocol/tss v0.0.0
	github.com/klauspost/cpuid/v2 v2.2.10 // indirect
	github.com/x448/float16 v0.8.4 // indirect
	github.com/zeebo/blake3 v0.2.3 // indirect
	golang.org/x/crypto v0.41.0 // indirect
	golang.org/x/sys v0.35.0 // indirect
)

replace github.com/dydxprotocol/v4-chain/protocol/tss => ../../tss

replace github.com/dydxprotocol/v4-chain/protocol/tss/third_party/chainlinksecp => ../../tss/third_party/chainlinksecp

replace go.dedis.ch/kyber/v3 => ../../tss/third_party/kyber
