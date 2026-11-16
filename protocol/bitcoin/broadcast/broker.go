// Package broadcast carries bounded committed public payment views. It has no
// SDK, account key, nonce, or consensus writer.
package broadcast

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
)

var ErrUnavailable = errors.New("committed payment state unavailable")

type Query struct {
	PermitID, After [32]byte
	Limit           uint32
}
type View struct {
	ChainID                               string
	NaxaGenesis, CommitID, BitcoinGenesis [32]byte
	Height                                int64
	IDs                                   [][32]byte
	Next                                  [32]byte
	Contract                              redemption.SigningContract
	Permit                                redemption.SignPermit
	Signed                                *redemption.SignedWithdrawal
	Phase                                 string
	CanonicalInclusion, Displaced         bool
}
type Reader interface {
	ReadCommitted(context.Context, Query) (View, error)
}
type response struct {
	view View
	err  error
}
type request struct {
	ctx    context.Context
	query  Query
	result chan response
}
type Broker struct {
	chain            string
	genesis, bitcoin [32]byte
	queue            chan request
	done             chan struct{}
	once             sync.Once
	mu               sync.Mutex
	highest          int64
	commit           [32]byte
}

func NewBroker(chain string, genesis, bitcoin [32]byte) *Broker {
	return &Broker{chain: chain, genesis: genesis, bitcoin: bitcoin, queue: make(chan request, 8), done: make(chan struct{})}
}
func (b *Broker) GenesisID() [32]byte { return b.genesis }
func (b *Broker) Close()              { b.once.Do(func() { close(b.done) }) }
func (b *Broker) Pending() int        { return len(b.queue) }
func (b *Broker) ReadCommitted(parent context.Context, q Query) (View, error) {
	var empty View
	if parent == nil || q.Limit > 8 || (q.PermitID != ([32]byte{}) && (q.After != ([32]byte{}) || q.Limit != 0)) {
		return empty, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	r := request{ctx, q, make(chan response, 1)}
	select {
	case <-b.done:
		return empty, ErrUnavailable
	default:
	}
	select {
	case <-ctx.Done():
		return empty, ctx.Err()
	case <-b.done:
		return empty, ErrUnavailable
	case b.queue <- r:
	default:
		return empty, ErrUnavailable
	}
	select {
	case <-ctx.Done():
		return empty, ctx.Err()
	case <-b.done:
		return empty, ErrUnavailable
	case out := <-r.result:
		if out.err != nil {
			return empty, out.err
		}
		v := out.view
		b.mu.Lock()
		defer b.mu.Unlock()
		if !b.domain(v) || v.Height < 1 || v.CommitID == ([32]byte{}) || v.Height < b.highest || (v.Height == b.highest && v.CommitID != b.commit) {
			return empty, ErrUnavailable
		}
		b.highest = v.Height
		b.commit = v.CommitID
		return v, nil
	}
}
func (b *Broker) domain(v View) bool {
	return v.ChainID == b.chain && v.NaxaGenesis == b.genesis && v.BitcoinGenesis == b.bitcoin
}
func (b *Broker) Drain(height int64, commit [32]byte, read func(Query) (View, error)) int {
	for scanned := 0; scanned < 8; scanned++ {
		var r request
		select {
		case <-b.done:
			return 0
		case r = <-b.queue:
		default:
			return 0
		}
		if r.ctx.Err() != nil {
			continue
		}
		v, e := guardedRead(read, r.query)
		if e == nil {
			v.Height = height
			v.CommitID = commit
			if !b.domain(v) || height < 1 || commit == ([32]byte{}) || len(v.IDs) > 8 || (v.Signed != nil && len(v.Signed.SignedTx) > 8192) {
				e = ErrUnavailable
			} else {
				raw, err := json.Marshal(v)
				e = err
				if len(raw) > 65536 {
					e = ErrUnavailable
				}
				if e == nil {
					var copy View
					e = json.Unmarshal(raw, &copy)
					v = copy
				}
			}
		}
		r.result <- response{v, e}
		return 1
	}
	return 0
}
func guardedRead(read func(Query) (View, error), q Query) (v View, err error) {
	defer func() {
		if recover() != nil {
			v = View{}
			err = ErrUnavailable
		}
	}()
	return read(q)
}
