package integration_test

import (
	"context"
	"naxa.local/tssnetworkvalidation/internal/runner"
	"testing"
	"time"
)

func TestMaintenanceAllNewIndependentWorkers(t *testing.T) {
	// Aggregate test budget: initial DKG (60s) + maintenance (180s) +
	// thirty signing ceremonies (30*60s) + bounded orchestration/close margin.
	// Race instrumentation does not relax any individual worker/step budget.
	b := binary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Minute)
	defer cancel()
	r, e := runner.RunMaintenanceValidation(ctx, b, stateParent(t), "all-new")
	if e != nil {
		t.Fatal(e)
	}
	if r.Status != "completed" || len(r.Sessions) != 1 || len(r.Sessions[0].Workers) != 6 || len(r.Sessions[0].Signatures) != 30 {
		t.Fatal("incomplete all-new maintenance")
	}
}
