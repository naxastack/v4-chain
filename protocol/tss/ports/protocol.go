// Package ports defines protocol and committed-state boundaries without NAXA
// application dependencies. Concrete ceremony lifecycles live in runtime.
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
