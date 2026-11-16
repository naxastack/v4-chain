package broadcast

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/broadcast/p2p"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
)

type Sender interface {
	Submit(context.Context, []byte) (p2p.Outcome, error)
	Close(context.Context) error
}
type RuntimeStatus struct {
	Running              bool
	LastClass, LastError string
	PermitID, TxID       [32]byte
	Attempts             uint64
}
type Runner struct {
	domain   Domain
	reader   Reader
	journal  *Journal
	sender   Sender
	step     sync.Mutex
	mu       sync.Mutex
	status   RuntimeStatus
	highest  int64
	commit   [32]byte
	lastNow  time.Time
	now      func() time.Time
	validate func(View) error
}

func NewRunner(domain Domain, reader Reader, journal *Journal, sender Sender) (*Runner, error) {
	if reader == nil || journal == nil || sender == nil || journal.Snapshot().Domain != domain {
		return nil, ErrSchedule
	}
	return &Runner{domain: domain, reader: reader, journal: journal, sender: sender, now: time.Now, validate: ValidatePaymentView}, nil
}
func ValidatePaymentView(v View) error {
	if v.Signed == nil || v.Permit.ID == ([32]byte{}) || v.Permit.ID != v.Signed.PermitID || v.Permit.PlanID != v.Signed.PlanID || v.Contract.Request.ChainID != v.ChainID || v.Contract.Request.Genesis != v.BitcoinGenesis || v.Contract.Request.State != redemption.Signed || v.Signed.AcceptedHeight > uint64(v.Height) || v.Signed.AcceptedHeight < v.Permit.AuthorizedHeight {
		return redemption.ErrState
	}
	if e := redemption.ValidatePermitContract(v.Contract, v.Permit); e != nil {
		return e
	}
	checked, e := redemption.VerifySignedTransaction(v.Contract, v.Signed.SignedTx)
	if e != nil {
		return e
	}
	if checked.TxID != v.Signed.TxID || checked.WTxID != v.Signed.WTxID {
		return redemption.ErrState
	}
	return nil
}
func (r *Runner) read(ctx context.Context, q Query) (View, error) {
	v, e := r.reader.ReadCommitted(ctx, q)
	if e != nil {
		return View{}, e
	}
	if v.ChainID != r.domain.ChainID || v.NaxaGenesis != r.domain.NaxaGenesis || v.BitcoinGenesis != r.domain.BitcoinGenesis || v.Height < 1 || v.CommitID == ([32]byte{}) || v.Height < r.highest || (v.Height == r.highest && v.CommitID != r.commit) {
		return View{}, ErrUnavailable
	}
	if len(v.IDs) > 8 || (v.Signed != nil && len(v.Signed.SignedTx) > 8192) {
		return View{}, ErrUnavailable
	}
	r.highest = v.Height
	r.commit = v.CommitID
	return v, nil
}
func (r *Runner) record(class string, id, tx [32]byte, e error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status.LastClass = class
	r.status.PermitID = id
	r.status.TxID = tx
	r.status.LastError = ""
	if e != nil {
		r.status.LastError = e.Error()
		if len(r.status.LastError) > 256 {
			r.status.LastError = r.status.LastError[:256]
		}
	}
}
func (r *Runner) Snapshot() RuntimeStatus { r.mu.Lock(); defer r.mu.Unlock(); return r.status }
func (r *Runner) Step(ctx context.Context) error {
	if !r.step.TryLock() {
		return ErrSchedule
	}
	defer r.step.Unlock()
	now := r.now()
	if !r.lastNow.IsZero() && now.Before(r.lastNow) {
		if e := r.journal.RebaseClock(now); e != nil {
			return e
		}
	}
	r.lastNow = now
	page, e := r.read(ctx, Query{After: r.journal.Snapshot().Cursor, Limit: 8})
	if e != nil {
		r.record("waiting_committed_state", [32]byte{}, [32]byte{}, e)
		return e
	}
	cursor := page.Next
	for index, id := range page.IDs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !r.journal.Due(id, now) {
			continue
		}
		v, e := r.read(ctx, Query{PermitID: id})
		if e != nil {
			r.record("waiting_committed_state", id, [32]byte{}, e)
			return e
		}
		if v.Signed == nil || v.Phase == redemption.PhaseSettled || v.CanonicalInclusion {
			continue
		}
		if v.Permit.ID != id {
			r.record("invalid", id, [32]byte{}, redemption.ErrState)
			continue
		}
		if e = r.validate(v); e != nil {
			r.record("invalid", id, [32]byte{}, e)
			continue
		}
		if e = r.journal.Begin(id, v.Signed.TxID, now); e != nil {
			return e
		}
		r.mu.Lock()
		r.status.Attempts++
		r.mu.Unlock()
		attemptCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		out, sendErr := r.sender.Submit(attemptCtx, v.Signed.SignedTx)
		cancel()
		if out.TxID != v.Signed.TxID {
			out.Class = "unknown"
			sendErr = redemption.ErrState
		}
		switch out.Class {
		case "written", "unknown", "unreachable", "closed":
		default:
			out.Class = "unknown"
		}
		if e = r.journal.Finish(id, out.Class, r.now()); e != nil {
			r.record("local_fault", id, v.Signed.TxID, e)
			return e
		}
		r.record(out.Class, id, v.Signed.TxID, sendErr)
		// Persist the last processed ID, not the page's last ID: otherwise one send
		// per page could repeatedly starve the other seven entries after wrapping.
		cursor = id
		if index == len(page.IDs)-1 && page.Next == ([32]byte{}) {
			cursor = [32]byte{}
		}
		break
	}
	if e = r.journal.SetCursor(cursor); e != nil {
		r.record("local_fault", [32]byte{}, [32]byte{}, e)
		return e
	}
	return nil
}
func (r *Runner) Run(ctx context.Context) error {
	r.mu.Lock()
	r.status.Running = true
	r.mu.Unlock()
	defer func() { r.mu.Lock(); r.status.Running = false; r.mu.Unlock() }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if e := r.Step(ctx); e != nil && ctx.Err() == nil {
			class := r.Snapshot().LastClass
			if class != "local_fault" && class != "waiting_committed_state" {
				r.record("waiting", [32]byte{}, [32]byte{}, e)
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
func (r *Runner) Close(ctx context.Context) error {
	// The owner cancels and joins Run before closing this runner.
	a := r.sender.Close(ctx)
	b := r.journal.Close()
	return errors.Join(a, b)
}
