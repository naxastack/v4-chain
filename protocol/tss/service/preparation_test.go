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

type preparedRunner struct {
	journal           *store.Journal
	preparation, runs int
	notReady          bool
}

func (p *preparedRunner) PrepareExecution(context.Context, Request) error {
	p.preparation++
	if p.notReady {
		return tss.ErrConfig
	}
	return nil
}
func (p *preparedRunner) Run(_ context.Context, q Request) error {
	p.runs++
	_, found, e := p.journal.FindSession(q.ID)
	if e != nil {
		return e
	}
	if !found {
		return tss.ErrProtocol
	}
	return nil
}
func TestExecutionReadinessRunsOnceBeforeReservation(t *testing.T) {
	home := filepath.Join(t.TempDir(), "scheduler")
	if _, e := store.InitIdentity(home); e != nil {
		t.Fatal(e)
	}
	j, e := store.OpenJournal(home, manifest.DefaultLimits())
	if e != nil {
		t.Fatal(e)
	}
	defer j.Close()
	inner := &preparedRunner{journal: j, notReady: true}
	r, e := NewDurableRunner(j, inner)
	if e != nil {
		t.Fatal(e)
	}
	q := Request{ID: [32]byte{3}, Operation: manifest.Refresh, Payload: []byte{1}}
	if e = r.Run(context.Background(), q); !errors.Is(e, tss.ErrConfig) {
		t.Fatal("unready execution accepted", e)
	}
	if _, found, e := j.FindSession(q.ID); e != nil || found || inner.runs != 0 || inner.preparation != 1 {
		t.Fatal("readiness failure consumed session", e, found, inner.runs, inner.preparation)
	}
	inner.notReady = false
	if e = r.Run(context.Background(), q); e != nil {
		t.Fatal(e)
	}
	if inner.preparation != 2 || inner.runs != 1 {
		t.Fatal("preparation duplicated or protocol missing")
	}
	if e = r.Run(context.Background(), q); !errors.Is(e, tss.ErrReplay) {
		t.Fatal("consumed session replayed", e)
	}
	if inner.preparation != 2 || inner.runs != 1 {
		t.Fatal("consumed session re-prepared")
	}
}
