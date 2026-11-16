package service

import (
	"context"
	core "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"testing"
	"time"
)

type failingExecution struct{}

func (failingExecution) Verify(context.Context, Request) error { return nil }
func (failingExecution) Run(context.Context, Request) error    { return core.ErrAuth }
func TestServiceFailureIsObservable(t *testing.T) {
	f := failingExecution{}
	s, e := New(f, f)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Submit(context.Background(), Request{ID: [32]byte{1}, Operation: manifest.DKG, Payload: []byte{1}}); e != nil {
		t.Fatal(e)
	}
	deadline := time.Now().Add(time.Second)
	for !s.Failed() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !s.Failed() {
		t.Fatal("failed execution reported healthy")
	}
}
