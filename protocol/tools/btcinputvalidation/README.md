# BTC input validation

Isolated D10 verification code. This module is not imported or registered by the chain.
Synthetic encoding vectors do not prove SPV, coverage, custody, or mint correctness.

The six golden bodies and digests come from naxa-docs at commit 9aebb8f,
spot-trade-plan/03-怎么做/03-充提转账流.md, section 10.6.7.
They must not be regenerated from the implementation under test.

Run on Ubuntu from this directory, with protoc 3.21.12, buf 1.26.1 and
protoc-gen-gocosmos 1.7.0 available on PATH:

    buf generate --template buf.gen.yaml --path proto/naxa/btc/validation/v1/phase1.proto
    go test -mod=readonly -count=1 -v ./...

Generation uses explicit input and only writes wiretypes. Do not use the repository
root generation script: it performs broad cleanup/copy/tidy operations. The earlier
claim that its find expression prunes the input root was disproved: -path consumes
-prune as its pattern, and the actual 132-file enumeration matches rg exactly.
The payload has no services, Any, timestamps, or duration fields; the production
gateway and type mappings therefore do not apply. Existing SDK transaction messages,
signing rules, module registration, and go.mod files are not changed.
