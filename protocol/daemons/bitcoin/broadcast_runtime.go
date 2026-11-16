package bitcoin

import (
	"context"
	"errors"
	"os"
	"sync"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/broadcast"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/broadcast/p2p"
)

type BroadcastRuntime struct {
	runner *broadcast.Runner
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
	err    error
}

func StartPaymentBroadcast(c BroadcastConfig, reader broadcast.Reader) (*BroadcastRuntime, error) {
	if !c.Enabled {
		return nil, nil
	}
	if e := os.Mkdir(c.StateDir, 0700); e != nil && !os.IsExist(e) {
		return nil, e
	}
	journal, e := broadcast.OpenJournal(c.StateDir, c.Domain)
	if e != nil {
		return nil, e
	}
	sender, e := p2p.NewSender(c.Peers, &chaincfg.RegressionNetParams)
	if e != nil {
		journal.Close()
		return nil, e
	}
	runner, e := broadcast.NewRunner(c.Domain, reader, journal, sender)
	if e != nil {
		journal.Close()
		sender.Close(context.Background())
		return nil, e
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &BroadcastRuntime{runner: runner, cancel: cancel, done: make(chan struct{})}
	go func() { defer close(r.done); _ = runner.Run(ctx) }()
	return r, nil
}
func (r *BroadcastRuntime) Snapshot() broadcast.RuntimeStatus {
	if r == nil {
		return broadcast.RuntimeStatus{LastClass: "disabled"}
	}
	return r.runner.Snapshot()
}
func (r *BroadcastRuntime) Close() error {
	if r == nil {
		return nil
	}
	r.once.Do(func() {
		started := time.Now()
		r.cancel()
		<-r.done
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		r.err = r.runner.Close(ctx)
		if time.Since(started) > 2*time.Second {
			r.err = errors.Join(r.err, errors.New("broadcast shutdown exceeded two seconds"))
		}
	})
	return r.err
}
