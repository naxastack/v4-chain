package tss

import (
	"context"
	core "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/service"
	"testing"
	"time"
)

type reportFailure struct{}

func (reportFailure) Verify(context.Context, service.Request) error { return nil }
func (reportFailure) Run(context.Context, service.Request) error    { return core.ErrAuth }
func TestRuntimeReportsFailedExecution(t *testing.T) {
	f := reportFailure{}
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
	deadline := time.Now().Add(time.Second)
	for !s.Failed() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	r := &Runtime{service: s}
	r.publish("observing", nil)
	if got := r.Snapshot(); got.Phase != "execution_failed" || !got.Error {
		t.Fatalf("failed execution hidden: %+v", got)
	}
}
