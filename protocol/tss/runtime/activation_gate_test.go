package runtime

import (
	"context"
	"errors"
	"testing"
)

func TestActivationGateRejectsMissingAndCancellation(t *testing.T) {
	if awaitCommittedActivation(context.Background(), nil, []byte{1}) == nil {
		t.Fatal("missing authorization accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false
	err := awaitCommittedActivation(ctx, func(context.Context, []byte) error { called = true; return nil }, []byte{1})
	if !errors.Is(err, context.Canceled) || called {
		t.Fatal(err, called)
	}
}
func TestActivationGateCopiesCertificate(t *testing.T) {
	raw := []byte{1}
	err := awaitCommittedActivation(context.Background(), func(_ context.Context, b []byte) error { b[0] = 2; return nil }, raw)
	if err != nil || raw[0] != 1 {
		t.Fatal(err, raw)
	}
}
