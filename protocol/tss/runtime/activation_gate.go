package runtime

import (
	"context"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"sync"
)

// ActivationGate persists/publishes an owned public prepared certificate and
// waits for its exact committed chain activation. Implementations must honor
// cancellation and must never treat local SDK success as chain authorization.
type ActivationGate func(context.Context, []byte) error

// The protocol loop must keep draining bounded network traffic while external
// consensus is pending. Ownership joins this one task during worker shutdown.
func beginCommittedActivation(ctx context.Context, gate ActivationGate, raw []byte, owned *sync.WaitGroup) <-chan error {
	result := make(chan error, 1)
	raw = append([]byte(nil), raw...)
	owned.Add(1)
	go func() {
		defer owned.Done()
		result <- awaitCommittedActivation(ctx, gate, raw)
	}()
	return result
}

func awaitCommittedActivation(ctx context.Context, g ActivationGate, raw []byte) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if g == nil || len(raw) == 0 || len(raw) > 65536 {
		return tss.ErrAuth
	}
	if e := g(ctx, append([]byte(nil), raw...)); e != nil {
		return e
	}
	return ctx.Err()
}

// RequireCommittedActivation configures a worker before Run, never during it.
func (w *DKGWorker) RequireCommittedActivation(g ActivationGate) error {
	if g == nil || w.started.Load() {
		return tss.ErrConfig
	}
	w.activationGate = g
	return nil
}
func (w *MaintenanceWorker) RequireCommittedActivation(g ActivationGate) error {
	if g == nil || w.started.Load() {
		return tss.ErrConfig
	}
	w.activationGate = g
	return nil
}
