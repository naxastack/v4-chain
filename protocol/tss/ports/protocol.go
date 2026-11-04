// Package ports reserves a higher-level protocol boundary. Concrete probe and
// initial DKG lifecycles currently live in runtime. Signing and maintenance
// remain unsupported by the validation CLI.
package ports

import (
	"context"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
)

type Protocol interface {
	Operation() manifest.Operation
	Run(context.Context) error
	Stop(context.Context) error
}
