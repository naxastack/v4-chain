package service

import (
	"context"
	"errors"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"testing"
	"time"
)

type fixture struct {
	entered chan struct{}
	exited  chan struct{}
}

func (f *fixture) Verify(context.Context, Request) error { return nil }
func (f *fixture) Run(ctx context.Context, _ Request) error {
	close(f.entered)
	<-ctx.Done()
	close(f.exited)
	return ctx.Err()
}
func TestCloseJoinsRunnerAndRejectsFurtherWork(t *testing.T) {
	f := &fixture{make(chan struct{}), make(chan struct{})}
	s, e := New(f, f)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	r := Request{ID: [32]byte{1}, Operation: manifest.DKG, Payload: []byte{1}}
	if e = s.Submit(context.Background(), r); e != nil {
		t.Fatal(e)
	}
	select {
	case <-f.entered:
	case <-time.After(time.Second):
		t.Fatal("runner not started")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	select {
	case <-f.exited:
	default:
		t.Fatal("close did not join")
	}
	if s.Submit(context.Background(), r) == nil {
		t.Fatal("accepted after close")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
}
func TestSigningUnavailableAndDependenciesRequired(t *testing.T) {
	if _, e := New(nil, nil); e == nil {
		t.Fatal("missing dependencies accepted")
	}
	f := &fixture{make(chan struct{}), make(chan struct{})}
	s, _ := New(f, f)
	if e := s.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e := s.Submit(context.Background(), Request{ID: [32]byte{1}, Operation: manifest.Sign, Payload: []byte{1}}); !errors.Is(e, tss.ErrOperationNotImplemented) {
		t.Fatal(e)
	}
}

func TestSigningNeedsExplicitCapabilitiesAndJoins(t *testing.T) {
	f := &fixture{make(chan struct{}), make(chan struct{})}
	if _, e := NewWithSigning(f, f, nil, f); e == nil {
		t.Fatal("missing authorizer")
	}
	s, e := NewWithSigning(f, f, f, f)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	if e = s.Submit(context.Background(), Request{ID: [32]byte{9}, Operation: manifest.Sign, Payload: []byte{1}}); e != nil {
		t.Fatal(e)
	}
	select {
	case <-f.entered:
	case <-time.After(time.Second):
		t.Fatal("signing not scheduled")
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	select {
	case <-f.exited:
	default:
		t.Fatal("signer not joined")
	}
}
