# Shared observation encoding

Canonical D10 payloads shared by the Bitcoin core and observer. This package
validates bytes and computes frozen domain-separated hashes; it does not grant
coverage, eligibility or issuance. Six frozen golden vectors must remain exact.

Production schema: `proto/naxa/btc/validation/v1/phase1.proto` at repository root.
The only production generated type package is `observation/wire`. The historical
D10 tools remain independent fixtures and must not be linked into a node binary.
The old observer-private generated copy has been removed to avoid duplicate
registration. Public message envelopes stay in x/btcbridge/types separately.

Generate with existing protoc 3.21.12 and protoc-gen-gocosmos v1.7.0. From the
repository root, use an isolated output directory and copy the generated file:

```bash
generated=$(mktemp -d /tmp/naxa-d13-codec.XXXXXX)
protoc --plugin=protoc-gen-gocosmos=/home/peter/go/bin/protoc-gen-gocosmos \
  -I proto --gocosmos_out=paths=source_relative:"$generated" \
  proto/naxa/btc/validation/v1/phase1.proto
cp "$generated/naxa/btc/validation/v1/phase1.pb.go" \
  protocol/bitcoin/observation/wire/phase1.pb.go
```

Do not hand-edit generated Go or regenerate golden expectations from this code.
Schema field numbers and hash domains are unchanged from D10; only the production
Go import path and source ownership changed. The independent module reuses the
existing public gogoproto v1.7.0, not an SDK dependency or reference checkout.
