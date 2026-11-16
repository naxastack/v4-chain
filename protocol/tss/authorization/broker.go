// Package authorization carries bounded, immutable public signing views from
// a host's committed-state callback. It contains no SDK or RPC client.
package authorization

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/redemption"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"sync"
	"time"
)

var ErrUnavailable = errors.New("committed signing state unavailable")

type Query struct {
	RequestID, After [32]byte
	Limit            uint32
}
type View struct {
	ChainID           string
	Genesis, CommitID [32]byte // Genesis pins the NAXA genesis document, not Bitcoin.
	Height            int64
	Requests          [][32]byte
	Next              [32]byte
	Contract          redemption.SigningContract
	Permit            redemption.SignPermit
	Attempt           redemption.SignAttempt
	Public            maintenance.PublicContext
	Executable        bool
	Reason            string
	Signed            *redemption.SignedWithdrawal
}
type Reader interface {
	ReadCommitted(context.Context, Query) (View, error)
}
type response struct {
	view View
	err  error
}
type request struct {
	query  Query
	ctx    context.Context
	result chan response
}
type Broker struct {
	chain   string
	genesis [32]byte
	queue   chan request
	done    chan struct{}
	once    sync.Once
	mu      sync.Mutex
	highest int64
	commit  [32]byte
}

func NewBroker(chain string, genesis [32]byte) *Broker {
	return &Broker{chain: chain, genesis: genesis, queue: make(chan request, 8), done: make(chan struct{})}
}
func (b *Broker) Pending() int { return len(b.queue) }
func (b *Broker) Close()       { b.once.Do(func() { close(b.done) }) }
func (b *Broker) ReadCommitted(parent context.Context, q Query) (View, error) {
	var empty View
	if parent == nil || q.Limit > 20 {
		return empty, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	req := request{query: q, ctx: ctx, result: make(chan response, 1)}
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
	case b.queue <- req:
	default:
		return empty, ErrUnavailable
	}
	select {
	case <-ctx.Done():
		return empty, ctx.Err()
	case <-b.done:
		return empty, ErrUnavailable
	case result := <-req.result:
		if result.err != nil {
			return empty, result.err
		}
		v := result.view
		b.mu.Lock()
		defer b.mu.Unlock()
		if v.ChainID != b.chain || v.Genesis != b.genesis || v.Height < 1 || v.CommitID == ([32]byte{}) || v.Height < b.highest || (v.Height == b.highest && v.CommitID != b.commit) {
			return empty, ErrUnavailable
		}
		b.highest = v.Height
		b.commit = v.CommitID
		return v, nil
	}
}

// Drain is called only on the application's serial, post-Commit path. It never
// waits for a caller or propagates read failures into a successful chain commit.
func (b *Broker) Drain(height int64, commit [32]byte, read func(Query) (View, error)) int {
	count := 0
	for scanned := 0; scanned < 8 && count < 4; scanned++ {
		var req request
		select {
		case <-b.done:
			return count
		case req = <-b.queue:
		default:
			return count
		}
		if req.ctx.Err() != nil {
			continue
		}
		v, e := guardedRead(read, req.query)
		if e == nil {
			if v.ChainID != b.chain || v.Genesis != b.genesis || height < 1 || commit == ([32]byte{}) {
				e = ErrUnavailable
			} else {
				v.Height = height
				v.CommitID = commit
				var raw []byte
				raw, e = json.Marshal(v)
				if e == nil && len(raw) > 65536 {
					e = ErrUnavailable
				}
				if e == nil {
					var copied View
					e = json.Unmarshal(raw, &copied)
					v = copied
				}
			}
		}
		req.result <- response{view: v, err: e}
		count++
	}
	return count
}

func (b *Broker) GenesisID() [32]byte { return b.genesis }

func guardedRead(read func(Query) (View, error), q Query) (v View, err error) {
	defer func() {
		if recover() != nil {
			v = View{}
			err = ErrUnavailable
		}
	}()
	return read(q)
}
