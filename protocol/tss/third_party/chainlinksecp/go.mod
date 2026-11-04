module github.com/dydxprotocol/v4-chain/protocol/tss/third_party/chainlinksecp

go 1.23.6

replace go.dedis.ch/kyber/v3 => ../kyber

require (
	github.com/btcsuite/btcd/btcec/v2 v2.3.4
	github.com/stretchr/testify v1.8.0
	go.dedis.ch/fixbuf v1.0.3
	go.dedis.ch/kyber/v3 v3.1.0
	golang.org/x/crypto v0.37.0
)

require (
	github.com/davecgh/go-spew v1.1.1 // indirect
	github.com/decred/dcrd/dcrec/secp256k1/v4 v4.0.1 // indirect
	github.com/pmezard/go-difflib v1.0.0 // indirect
	go.dedis.ch/protobuf v1.0.11 // indirect
	golang.org/x/sys v0.32.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)
