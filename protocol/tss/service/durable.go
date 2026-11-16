package service

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
)

// DurableRunner owns an execution-only journal in a SEPARATE scheduler home.
// Never share it with a worker's transcript journal. A successful Run means
// computation returned, not that governance or local share activation succeeded.
// ExecutionPreparer checks local readiness once, before consuming a session.
// It must not send SDK messages or reserve nonces.
type ExecutionPreparer interface {
	PrepareExecution(context.Context, Request) error
}

type DurableRunner struct {
	journal *store.Journal
	inner   Runner
	signing bool
}

func NewDurableRunner(j *store.Journal, inner Runner) (*DurableRunner, error) {
	if j == nil || inner == nil {
		return nil, tss.ErrConfig
	}
	if _, e := j.Recover(); e != nil {
		return nil, e
	}
	return &DurableRunner{journal: j, inner: inner}, nil
}
func (r *DurableRunner) Run(ctx context.Context, q Request) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if q.ID == ([32]byte{}) || len(q.Payload) == 0 || len(q.Payload) > 65536 {
		return tss.ErrConfig
	}
	if q.Operation != manifest.DKG && q.Operation != manifest.Refresh && q.Operation != manifest.Reshare && !(r.signing && q.Operation == manifest.Sign) {
		return tss.ErrOperationNotImplemented
	}
	if _, found, e := r.journal.FindSession(q.ID); e != nil {
		return e
	} else if found {
		return tss.ErrReplay
	}
	if preparer, ok := r.inner.(ExecutionPreparer); ok {
		if e := preparer.PrepareExecution(ctx, q); e != nil {
			return e
		}
	}
	h := sha256.New()
	h.Write([]byte("naxa/tss/scheduler/execution/v1"))
	h.Write(q.ID[:])
	h.Write([]byte{byte(q.Operation)})
	var n [4]byte
	binary.BigEndian.PutUint32(n[:], uint32(len(q.Payload)))
	h.Write(n[:])
	h.Write(q.Payload)
	var digest [32]byte
	copy(digest[:], h.Sum(nil))
	if e := r.journal.ReserveSession(q.ID, digest); e != nil {
		return e
	}
	// Reservation is synchronous before the inner runner can send any message.
	e := r.inner.Run(ctx, q)
	status := store.Completed
	if e != nil {
		status = store.Interrupted
	}
	finish := r.journal.Finish(q.ID, status, store.Summary{})
	return errors.Join(e, finish)
}

func NewSigningDurableRunner(j *store.Journal, inner Runner) (*DurableRunner, error) {
	r, e := NewDurableRunner(j, inner)
	if e != nil {
		return nil, e
	}
	r.signing = true
	return r, nil
}
