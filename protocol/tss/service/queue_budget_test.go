package service

import (
	"context"
	"errors"
	core "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"testing"
	"time"
)

func TestQueueBudgetAndCloseDiscardPending(t *testing.T) {
	f := &fixture{make(chan struct{}), make(chan struct{})}
	s, e := New(f, f)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	request := func(id byte, n int) Request {
		return Request{ID: [32]byte{id}, Operation: manifest.DKG, Payload: make([]byte, n)}
	}
	if e = s.Submit(context.Background(), request(1, 1)); e != nil {
		t.Fatal(e)
	}
	select {
	case <-f.entered:
	case <-time.After(time.Second):
		t.Fatal("runner not started")
	}
	for id := byte(2); id <= 9; id++ {
		if e = s.Submit(context.Background(), request(id, 65536)); e != nil {
			t.Fatal("valid queue boundary", id, e)
		}
	}
	if e = s.Submit(context.Background(), request(10, 1)); !errors.Is(e, core.ErrResource) {
		t.Fatal("queue overflow admitted", e)
	}
	if e = s.Submit(context.Background(), request(2, 1)); !errors.Is(e, core.ErrReplay) {
		t.Fatal("duplicate changed queue budget", e)
	}
	if e = s.Submit(context.Background(), request(11, 65537)); !errors.Is(e, core.ErrConfig) {
		t.Fatal("oversize payload admitted", e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.bytes != 0 || len(s.pending) != 0 || len(s.queue) != 0 {
		t.Fatal("close retained owned queue state")
	}
}
