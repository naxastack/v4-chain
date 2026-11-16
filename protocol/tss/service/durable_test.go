package service

import (
	"context"
	"errors"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	"path/filepath"
	"testing"
)

type countedRunner struct {
	calls int
	err   error
}

func (r *countedRunner) Run(context.Context, Request) error { r.calls++; return r.err }
func TestDurableRunnerFailureCannotReplayAfterRestart(t *testing.T) {
	home := filepath.Join(t.TempDir(), "scheduler")
	if _, e := store.InitIdentity(home); e != nil {
		t.Fatal(e)
	}
	j, e := store.OpenJournal(home, manifest.DefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	inner := &countedRunner{err: context.Canceled}
	r, e := NewDurableRunner(j, inner)
	if e != nil {
		t.Fatal(e)
	}
	req := Request{ID: [32]byte{1}, Operation: manifest.DKG, Payload: []byte{1}}
	if !errors.Is(r.Run(context.Background(), req), context.Canceled) {
		t.Fatal("lost error")
	}
	if inner.calls != 1 {
		t.Fatal(inner.calls)
	}
	if e = j.Close(); e != nil {
		t.Fatal(e)
	}
	j, e = store.OpenJournal(home, manifest.DefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	r, e = NewDurableRunner(j, inner)
	if e != nil {
		t.Fatal(e)
	}
	if e = r.Run(context.Background(), req); !errors.Is(e, tss.ErrReplay) {
		t.Fatal(e)
	}
	if inner.calls != 1 {
		t.Fatal("replayed computation")
	}
}

func TestDurableRunnerReservationFailureDoesNotCallProtocol(t *testing.T) {
	home := filepath.Join(t.TempDir(), "scheduler")
	if _, e := store.InitIdentity(home); e != nil {
		t.Fatal(e)
	}
	j, e := store.OpenJournal(home, manifest.DefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	inner := &countedRunner{}
	r, e := NewDurableRunner(j, inner)
	if e != nil {
		t.Fatal(e)
	}
	if e = j.Close(); e != nil {
		t.Fatal(e)
	}
	if r.Run(context.Background(), Request{ID: [32]byte{1}, Operation: manifest.DKG, Payload: []byte{1}}) == nil {
		t.Fatal("accepted closed store")
	}
	if inner.calls != 0 {
		t.Fatal("protocol ran before durable reservation")
	}
}
