package tss

import (
	"context"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/service"
	"testing"
	"time"
)

type ownedStoreRunner struct{ entered chan struct{} }

func (f ownedStoreRunner) Verify(context.Context, service.Request) error { return nil }
func (f ownedStoreRunner) Run(ctx context.Context, _ service.Request) error {
	close(f.entered)
	<-ctx.Done()
	return ctx.Err()
}
func TestPollingDoesNotReconcileWhileWorkerOwnsStore(t *testing.T) {
	f := ownedStoreRunner{make(chan struct{})}
	s, e := service.New(f, f)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Submit(context.Background(), service.Request{ID: [32]byte{1}, Operation: manifest.DKG, Payload: []byte{1}}); e != nil {
		t.Fatal(e)
	}
	select {
	case <-f.entered:
	case <-time.After(time.Second):
		t.Fatal("runner did not start")
	}
	// Nil discovery/state are deliberate: busy polling must not access either,
	// and in particular cannot reach a historical activation's private store.
	r := &Runtime{service: s}
	if e = r.poll(context.Background()); e != nil {
		t.Fatal(e)
	}
	if !s.Busy() {
		t.Fatal("active worker lost ownership")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	if s.Busy() {
		t.Fatal("closed worker retained ownership")
	}
}
