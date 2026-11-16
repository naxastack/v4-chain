#!/usr/bin/env bash
set -euo pipefail
# Generate only the BTC module; never remove or regenerate unrelated outputs.
root=$(git -C "$(dirname "${BASH_SOURCE[0]}")/.." rev-parse --show-toplevel)
go_binary=${GO_BINARY:-go}
swagger_plugin=${SWAGGER_PLUGIN:-$(command -v protoc-gen-swagger || true)}
[[ -x "$swagger_plugin" ]] || { echo 'Set SWAGGER_PLUGIN to a pinned grpc-gateway v1.16.0 protoc-gen-swagger binary.' >&2; exit 1; }
command -v protoc >/dev/null
command -v protoc-gen-gocosmos >/dev/null
command -v protoc-gen-grpc-gateway >/dev/null
python3 -c 'import yaml' >/dev/null
sdk=$(cd "$root/protocol" && "$go_binary" list -m -f '{{.Dir}}' github.com/cosmos/cosmos-sdk)
gogo=$(cd "$root/protocol" && "$go_binary" list -m -f '{{.Dir}}' github.com/cosmos/gogoproto)
gateway=$(cd "$root/protocol" && "$go_binary" list -m -f '{{.Dir}}' github.com/grpc-ecosystem/grpc-gateway)
stage=$(mktemp -d /tmp/naxa-btcbridge-gen.XXXXXX)
cd "$root/proto"
# Gocosmos requires one Go package per invocation. Generate the shared,
# SDK-independent data package separately before the SDK service wrappers.
protoc -I . -I "$gogo" --gocosmos_out=paths=source_relative:"$stage" dydxprotocol/btcregistry/registry.proto
protoc -I . -I "$sdk/proto" -I "$gogo" -I "$gateway/third_party/googleapis" -I /usr/include \
  --gocosmos_out=plugins=grpc,paths=source_relative:"$stage" \
  --grpc-gateway_out=paths=source_relative,logtostderr=true,allow_colon_final_segments=true:"$stage" \
  --plugin=protoc-gen-swagger="$swagger_plugin" \
  --swagger_out=fqn_for_swagger_name=true,simple_operation_ids=true:"$stage" \
  dydxprotocol/btcbridge/btcbridge.proto
mkdir -p "$root/protocol/bitcoin/registry/registrywire"
if ! cmp -s "$stage/dydxprotocol/btcregistry/registry.pb.go" "$root/protocol/bitcoin/registry/registrywire/registry.pb.go"; then
  cp "$stage/dydxprotocol/btcregistry/registry.pb.go" "$root/protocol/bitcoin/registry/registrywire/registry.pb.go"
fi
cp "$root/protocol/client/docs/swagger-ui/swagger.yaml" "$stage/swagger.yaml"
python3 "$root/protocol/scripts/merge-btcbridge-swagger.py" "$stage/swagger.yaml" "$stage/dydxprotocol/btcbridge/btcbridge.swagger.json"
for file in btcbridge.pb.go btcbridge.pb.gw.go; do
  if ! cmp -s "$stage/dydxprotocol/btcbridge/$file" "$root/protocol/x/btcbridge/types/$file"; then
    cp "$stage/dydxprotocol/btcbridge/$file" "$root/protocol/x/btcbridge/types/$file"
  fi
done
if ! cmp -s "$stage/swagger.yaml" "$root/protocol/client/docs/swagger-ui/swagger.yaml"; then
  cp "$stage/swagger.yaml" "$root/protocol/client/docs/swagger-ui/swagger.yaml"
fi
sha256sum "$root/protocol/bitcoin/registry/registrywire/registry.pb.go" "$root/protocol/x/btcbridge/types/btcbridge.pb.go" "$root/protocol/x/btcbridge/types/btcbridge.pb.gw.go" "$root/protocol/client/docs/swagger-ui/swagger.yaml"
printf 'Generation complete; recoverable staging: %s\n' "$stage"
