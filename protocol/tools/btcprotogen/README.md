# Isolated Bitcoin Proto tooling

This module pins grpc-gateway v1.16.0 tooling without adding generator-only
dependencies to the node runtime module. It is not a node deployment component.
Do not build or modify any reference repository to obtain this tool.

From this directory on Ubuntu:

```sh
GOPROXY=off GOFLAGS=-mod=readonly /usr/local/go/bin/go build -p 1 \
  -o /tmp/naxa-protoc-gen-swagger \
  github.com/grpc-ecosystem/grpc-gateway/protoc-gen-swagger
```

Then from `protocol/`:

```sh
PATH=/usr/local/go/bin:/home/peter/go/bin:/usr/local/bin:/usr/bin:/bin \
SWAGGER_PLUGIN=/tmp/naxa-protoc-gen-swagger \
GOPROXY=off GOFLAGS=-mod=readonly bash scripts/generate-btcbridge.sh
```

The existing script generates only BTC Go/gateway outputs and merges BTC Swagger
definitions. Its temporary output is recoverable; never hand-edit `.pb.go` files.
