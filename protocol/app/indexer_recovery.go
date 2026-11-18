package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"cosmossdk.io/log"
	abci "github.com/cometbft/cometbft/abci/types"
	"github.com/cosmos/cosmos-sdk/client"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/indexer/msgsender"
	"github.com/dydxprotocol/v4-chain/protocol/indexer/recovery"
)

type acknowledgedIndexerSender interface {
	msgsender.IndexerMessageSender
	SendOnchainDataWithAck(context.Context, msgsender.Message) error
}
type nodeIndexerRuntime struct {
	mu              sync.Mutex
	path            string
	sender          acknowledgedIndexerSender
	logger          log.Logger
	archive         *recovery.Archive
	latest, genesis *recovery.Record
	history         recovery.History
	cancel          context.CancelFunc
	wg              sync.WaitGroup
}

func newNodeIndexerRuntime(home string, sender msgsender.IndexerMessageSender, logger log.Logger) *nodeIndexerRuntime {
	ack, ok := sender.(acknowledgedIndexerSender)
	if !ok || home == "" {
		return nil
	}
	return &nodeIndexerRuntime{path: filepath.Join(home, "data", "indexer-outbox"), sender: ack, logger: logger}
}
func (n *nodeIndexerRuntime) capture(r recovery.Record) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if r.Height == 0 {
		copy := r
		n.genesis = &copy
	} else {
		copy := r
		n.latest = &copy
	}
}
func (n *nodeIndexerRuntime) stage() {
	n.mu.Lock()
	defer n.mu.Unlock()
	candidate := n.latest
	if candidate == nil {
		candidate = n.genesis
	}
	if candidate == nil {
		return
	}
	if n.archive == nil {
		archive, e := recovery.Open(n.path, candidate.Chain, 1<<30)
		if e != nil {
			n.logger.Error("INDEXER_ARCHIVE_BLOCKED", "error", e)
			return
		}
		n.archive = archive
		ctx, cancel := context.WithCancel(context.Background())
		n.cancel = cancel
		n.wg.Add(1)
		go n.run(ctx, archive)
	}
	for _, r := range []*recovery.Record{n.genesis, n.latest} {
		if r != nil {
			if e := n.archive.Stage(*r); e != nil {
				n.logger.Error("INDEXER_ARCHIVE_STAGE_FAILED", "height", r.Height, "error", e)
			}
		}
	}
}
func (n *nodeIndexerRuntime) committed(height int64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.archive == nil {
		return
	}
	for _, r := range []*recovery.Record{n.genesis, n.latest} {
		if r != nil && r.Height <= height {
			if e := n.archive.Confirm(r.Height, r.BlockHash); e != nil {
				n.logger.Error("INDEXER_ARCHIVE_CONFIRM_FAILED", "height", r.Height, "error", e)
			}
		}
	}
	if height > 0 {
		n.genesis = nil
	}
}
func (n *nodeIndexerRuntime) run(ctx context.Context, archive *recovery.Archive) {
	defer n.wg.Done()
	timer := time.NewTicker(time.Second)
	defer timer.Stop()
	for {
		n.mu.Lock()
		history := n.history
		n.mu.Unlock()
		e := archive.Pump(ctx, history, func(parent context.Context, r recovery.Record) error {
			child, cancel := context.WithTimeout(parent, 30*time.Second)
			defer cancel()
			m := msgsender.Message{Key: []byte("naxa:" + r.Chain), Value: r.Payload}
			for _, h := range []msgsender.MessageHeader{{Key: []byte("Naxa-Chain-Id"), Value: []byte(r.Chain)}, {Key: []byte("Naxa-Block-Hash"), Value: []byte(r.BlockHash)}, {Key: []byte("Naxa-Payload-Sha256"), Value: []byte(r.Digest)}} {
				m = m.AddHeader(h)
			}
			return n.sender.SendOnchainDataWithAck(child, m)
		}, 128)
		if e != nil && !errors.Is(e, recovery.ErrMissing) && ctx.Err() == nil {
			n.logger.Error("INDEXER_REPLAY_BLOCKED", "next", archive.Next(), "error", e)
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}
func (n *nodeIndexerRuntime) close() error {
	if n == nil {
		return nil
	}
	n.mu.Lock()
	cancel := n.cancel
	n.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	n.wg.Wait()
	n.mu.Lock()
	defer n.mu.Unlock()
	var e error
	if n.archive != nil {
		e = n.archive.Close()
	}
	return errors.Join(e, n.sender.Close())
}
func (n *nodeIndexerRuntime) token() (string, error) {
	dir := filepath.Dir(filepath.Dir(n.path))
	path := filepath.Join(dir, "config", "indexer-recovery.token")
	if b, e := os.ReadFile(path); e == nil {
		info, e := os.Lstat(path)
		if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return "", fmt.Errorf("insecure recovery token file")
		}
		token := strings.TrimSpace(string(b))
		if len(token) != 64 {
			return "", fmt.Errorf("invalid recovery token file")
		}
		return token, nil
	} else if !errors.Is(e, os.ErrNotExist) {
		return "", e
	}
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return "", e
	}
	b := make([]byte, 32)
	if _, e := rand.Read(b); e != nil {
		return "", e
	}
	token := hex.EncodeToString(b)
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return "", e
	}
	_, e = f.WriteString(token + "\n")
	if e == nil {
		e = f.Sync()
	}
	return token, errors.Join(e, f.Close())
}
func (app *App) indexerHistoryEvent(ctx sdk.Context) ([]abci.Event, error) {
	if app.indexerRuntime == nil {
		return nil, nil
	}
	block := app.IndexerEventManager.ProduceBlock(ctx)
	if block == nil {
		return nil, nil
	}
	payload, e := proto.Marshal(block)
	if e != nil {
		return nil, e
	}
	hash := hex.EncodeToString(ctx.HeaderHash())
	if hash == "" {
		hash = strings.Repeat("0", 64)
	}
	r := recovery.NewRecord(ctx.ChainID(), ctx.BlockHeight(), hash, payload)
	event, e := recovery.HistoryEvent(r)
	if e != nil {
		return nil, e
	}
	app.indexerRuntime.capture(r)
	events := []abci.Event{event}
	app.indexerRuntime.mu.Lock()
	genesis := app.indexerRuntime.genesis
	app.indexerRuntime.mu.Unlock()
	if genesis != nil && r.Height > 0 {
		g, e := recovery.HistoryEvent(*genesis)
		if e != nil {
			return nil, e
		}
		events = append(events, g)
	}
	return events, nil
}

// FinalizeBlock preserves public history material without indexing its large
// payload attribute. This changes neither consensus KV writes nor AppHash.
func (app *App) FinalizeBlock(req *abci.RequestFinalizeBlock) (*abci.ResponseFinalizeBlock, error) {
	res, e := app.BaseApp.FinalizeBlock(req)
	if e != nil {
		return res, e
	}
	for i := range res.Events {
		if res.Events[i].Type == recovery.HistoryEventType {
			for j := range res.Events[i].Attributes {
				res.Events[i].Attributes[j].Index = false
			}
		}
	}
	return res, nil
}
func (n *nodeIndexerRuntime) bindHistory(clientCtx client.Context) recovery.History {
	history := recovery.HistoryFunc(func(ctx context.Context, height int64) (recovery.Record, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		info, e := clientCtx.Client.ABCIInfo(ctx)
		if e != nil {
			return recovery.Record{}, e
		}
		target := height
		if target == 0 {
			target = 1
		}
		if target > info.Response.LastBlockHeight {
			return recovery.Record{}, recovery.ErrMissing
		}
		block, e := clientCtx.Client.Block(ctx, &target)
		if e != nil {
			return recovery.Record{}, e
		}
		if block.Block == nil || block.Block.Height != target || block.Block.ChainID == "" {
			return recovery.Record{}, recovery.ErrConflict
		}
		hash := strings.ToLower(block.BlockID.Hash.String())
		chain := block.Block.ChainID
		n.mu.Lock()
		archive := n.archive
		n.mu.Unlock()
		if archive != nil {
			if r, e := archive.Read(height); e == nil {
				if r.Chain != chain || (height > 0 && r.BlockHash != hash) {
					return recovery.Record{}, recovery.ErrConflict
				}
				return r, nil
			} else if !errors.Is(e, recovery.ErrMissing) {
				return recovery.Record{}, e
			}
		}
		result, e := clientCtx.Client.BlockResults(ctx, &target)
		if e != nil {
			return recovery.Record{}, e
		}
		if result.Height != target {
			return recovery.Record{}, recovery.ErrConflict
		}
		return recovery.ExtractHistory(chain, height, hash, result.FinalizeBlockEvents)
	})
	n.mu.Lock()
	n.history = history
	n.mu.Unlock()
	return history
}
