package noderuntime

import (
	"context"
	"errors"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/p2psource"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/registry"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
	"testing"
)

func TestRegistryBudgetKeepsBitcoinAdmissionIndependent(t *testing.T) {
	local := errors.Join(registry.ErrLocalBudget, store.ErrBudget)
	refreshed, invalidated := 0, 0
	result := refreshTickAdmission(context.Background(), local, func(context.Context) error { refreshed++; return nil }, func() { invalidated++ })
	if refreshed != 1 || invalidated != 0 || !errors.Is(result, registry.ErrLocalBudget) {
		t.Fatal("registry quota changed Bitcoin admission", refreshed, invalidated, result)
	}
	for _, fatal := range []error{store.ErrCorrupt, store.ErrBudget} {
		refreshed, invalidated = 0, 0
		refreshTickAdmission(context.Background(), fatal, func(context.Context) error { refreshed++; return nil }, func() { invalidated++ })
		if refreshed != 0 || invalidated != 1 {
			t.Fatal(fatal, refreshed, invalidated)
		}
	}
	result = refreshTickAdmission(context.Background(), local, func(context.Context) error { return p2psource.ErrClosed }, func() { t.Fatal("quota invalidated independently") })
	if !errors.Is(result, p2psource.ErrClosed) || errors.Is(result, registry.ErrLocalBudget) {
		t.Fatal("closed Bitcoin source hidden behind quota", result)
	}
}
