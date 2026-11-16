package runtime

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestActivationWaitDoesNotBlockProtocolLoopAndJoins(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	entered := make(chan struct{})
	var owned sync.WaitGroup
	returned := make(chan (<-chan error), 1)
	go func() {
		returned <- beginCommittedActivation(ctx, func(ctx context.Context, _ []byte) error { close(entered); <-ctx.Done(); return ctx.Err() }, []byte{1}, &owned)
	}()
	var result <-chan error
	select {
	case result = <-returned:
	case <-time.After(time.Second):
		t.Fatal("external activation wait blocked protocol loop")
	}
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("activation task did not start")
	}
	select {
	case <-result:
		t.Fatal("unapproved activation completed")
	default:
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("activation task ignored cancellation")
	}
	joined := make(chan struct{})
	go func() { owned.Wait(); close(joined) }()
	select {
	case <-joined:
	case <-time.After(time.Second):
		t.Fatal("owned activation task leaked")
	}
}
