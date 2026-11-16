package integration_test

import (
	"context"
	"naxa.local/tssnetworkvalidation/internal/runner"
	"testing"
	"time"
)

func TestContinuousRejoinIndependentWorkers(t *testing.T) {
	b := binary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	r, e := runner.RunMaintenanceValidation(ctx, b, stateParent(t), "continuous-rejoin")
	if e != nil {
		t.Fatal(e)
	}
	if r.Status != "completed" || len(r.Sessions) != 5 {
		t.Fatal("continuous maintenance incomplete")
	}
	for i, s := range r.Sessions {
		if len(s.Signatures) == 0 {
			t.Fatal("maintained shares were not verified by signing", i)
		}
	}
}
