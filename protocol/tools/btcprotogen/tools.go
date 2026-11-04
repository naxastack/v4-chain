//go:build tools

// Package tools pins the legacy Swagger generator separately from runtime deps.
package tools

import _ "github.com/grpc-ecosystem/grpc-gateway/protoc-gen-swagger"
