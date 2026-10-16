# BTC storage compatibility validation

Isolated D10-T02 fixtures for the existing chain-selected LevelDB and Snappy
versions. No production scanner, chain integration, key management or minting
is implemented here. No Cosmos SDK, THORNode or Babylon module is imported.

Run from this directory on Ubuntu:

    GOMAXPROCS=2 go test -mod=readonly -count=1 -v ./...
    GOMAXPROCS=2 go test -mod=readonly -race -count=1 ./...
    go mod verify
    go list -mod=readonly -deps -test ./...

The fixture writes block facts, an event, an outbox item and a checkpoint in a
single WriteBatch with Sync=true. Tests cover snapshots, normal reopen, abrupt
process exit before a write and after synchronous write, and rejection by a
closed database. Temporary databases are created only by testing.T.TempDir.

An abrupt process exit is NOT a machine power failure or injected I/O error.
These tests do not prove ENOSPC handling, torn-write recovery, the production
schema, scanner scheduling, all filesystem durability guarantees or bank
transaction atomicity. Those remain adapter/integration acceptance work.

The initial go.sum entries were copied from the chain baseline at 37e1e35c.
The remaining graph metadata was fetched with command-scoped
GOPROXY=https://goproxy.cn and GOSUMDB=sum.golang.org, then verified with
go mod verify. No global Go configuration or checksum bypass was used.
Older go.mod-only entries support the
upstream module graph and do not add those packages to the compiled imports.
Dependencies remain unmodified in the Go
module cache; their original LICENSE files apply. The isolated module does not
alter the production go.mod/go.sum or their replace directives.

For bounded offline evidence collection, run `bash verify.sh /absolute/new/logdir`.
The script captures commands and individual exit statuses; a missing full module
graph or a timed-out verification is a failure, even when directed tests pass.
