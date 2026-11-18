package keeper

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/dydxprotocol/v4-chain/protocol/indexer/msgsender"
	"github.com/dydxprotocol/v4-chain/protocol/x/clob/types"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type spotOrderbookPublisher struct {
	markets      []uint32
	nextMarket   int
	mu           sync.Mutex
	epoch        string
	publisher    string
	sequences    map[uint32]uint64
	lastSnapshot map[uint32]int64
}

func newSpotOrderbookPublisher() *spotOrderbookPublisher {
	if os.Getenv("NAXA_SPOT_ORDERBOOK_ENABLED") != "1" {
		return nil
	}
	id := os.Getenv("NAXA_SPOT_PUBLISHER_ID")
	if id == "" {
		return nil
	}
	var entropy [16]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return nil
	}
	markets := []uint32{}
	seen := map[uint32]bool{}
	for _, text := range strings.Split(os.Getenv("NAXA_SPOT_MARKETS"), ",") {
		n, err := strconv.ParseUint(text, 10, 32)
		if err != nil || seen[uint32(n)] || len(markets) >= 64 {
			return nil
		}
		seen[uint32(n)] = true
		markets = append(markets, uint32(n))
	}
	if len(markets) == 0 {
		return nil
	}
	return &spotOrderbookPublisher{markets: markets, epoch: hex.EncodeToString(entropy[:]), publisher: id, sequences: map[uint32]uint64{}, lastSnapshot: map[uint32]int64{}}
}
func (p *spotOrderbookPublisher) emit(ctx sdk.Context, market uint32, kind string, m msgsender.Message, extra map[string]string, send func(msgsender.Message)) {
	if _, ok := p.sequences[market]; !ok && len(p.sequences) >= 64 {
		return
	}
	allowed := false
	for _, id := range p.markets {
		if id == market {
			allowed = true
			break
		}
	}
	if !allowed {
		return
	}
	p.sequences[market]++
	headers := map[string]string{"version": "1", "chainId": ctx.ChainID(), "publisherId": p.publisher, "sourceEpoch": p.epoch, "clobPairId": strconv.FormatUint(uint64(market), 10), "sequence": strconv.FormatUint(p.sequences[market], 10), "kind": kind, "committedHeight": strconv.FormatInt(ctx.BlockHeight(), 10), "blockTime": ctx.BlockTime().UTC().Format("2006-01-02T15:04:05.000Z"), "publishedAt": time.Now().UTC().Format("2006-01-02T15:04:05.000Z")}
	for key, value := range extra {
		headers[key] = value
	}
	m.SpotOffchain = true
	// A fixed key and one configured partition preserve the publisher order.
	m.Key = []byte(ctx.ChainID() + ":" + p.publisher)
	for key, value := range headers {
		m = m.AddHeader(msgsender.MessageHeader{Key: []byte("naxa-spot-" + key), Value: []byte(value)})
	}
	send(m)
}
func (k Keeper) PublishSpotDelta(ctx sdk.Context, market uint32, m msgsender.Message) {
	p := k.spotPublisher
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.emit(ctx, market, "delta", m, nil, func(frame msgsender.Message) {
		if !k.sendSpotBatch([]msgsender.Message{frame}) {
			ctx.Logger().Error("SPOT_ORDERBOOK_QUEUE_FULL")
		}
	})
}

// PublishSpotOrderbookCheckpoint must be called from the serialized PrepareCheckState owner.
func (k Keeper) PublishSpotOrderbookCheckpoint(ctx sdk.Context) {
	p := k.spotPublisher
	if p == nil || !k.GetIndexerEventManager().Enabled() {
		return
	}
	source, ok := k.MemClob.(interface {
		GetBoundedOrderbookSnapshot(sdk.Context, types.ClobPairId, int, int, time.Duration) (*types.OffchainUpdates, error)
	})
	if !ok {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	deadline := time.Now().Add(20 * time.Millisecond)
	for scanned := 0; scanned < len(p.markets); scanned++ {
		if time.Now().After(deadline) {
			return
		}
		index := p.nextMarket % len(p.markets)
		p.nextMarket = (index + 1) % len(p.markets)
		market, found := k.GetClobPair(ctx, types.ClobPairId(p.markets[index]))
		if !found || market.GetSpotClobMetadata() == nil {
			continue
		}

		id := uint32(market.Id)
		last, seen := p.lastSnapshot[id]
		if !seen || ctx.BlockHeight()-last >= 10 {
			updates, err := source.GetBoundedOrderbookSnapshot(ctx, market.GetClobPairId(), 4096, 4<<20, time.Until(deadline))
			if err != nil {
				ctx.Logger().Error("SPOT_ORDERBOOK_SNAPSHOT_LIMIT", "error", err.Error())
				continue
			}
			hash := sha256.New()
			var length [4]byte
			for _, u := range updates.Messages {
				binary.BigEndian.PutUint32(length[:], uint32(len(u.Message.Value)))
				hash.Write(length[:])
				hash.Write(u.Message.Value)
			}
			sid := p.epoch + ":" + strconv.FormatUint(p.sequences[id]+1, 10)
			extra := map[string]string{"snapshotId": sid, "count": strconv.Itoa(len(updates.Messages)), "digest": hex.EncodeToString(hash.Sum(nil))}
			frames := []msgsender.Message{}
			frameBytes := int64(0)
			overBudget := false
			collect := func(m msgsender.Message) {
				frameBytes += msgsender.OffchainMessageSize(m)
				if frameBytes > 4<<20 || time.Now().After(deadline) {
					overBudget = true
					return
				}
				frames = append(frames, m)
			}
			p.emit(ctx, id, "snapshot_begin", msgsender.Message{}, extra, collect)
			for _, u := range updates.Messages {
				if overBudget {
					break
				}
				p.emit(ctx, id, "snapshot_order", u.Message, extra, collect)
			}
			if !overBudget {
				p.emit(ctx, id, "snapshot_end", msgsender.Message{}, extra, collect)
			}
			if !overBudget && k.sendSpotBatch(frames) {
				p.lastSnapshot[id] = ctx.BlockHeight()
			} else {
				ctx.Logger().Error("SPOT_ORDERBOOK_SNAPSHOT_NOT_QUEUED")
			}
		}
		p.emit(ctx, id, "heartbeat", msgsender.Message{}, nil, func(frame msgsender.Message) {
			if !k.sendSpotBatch([]msgsender.Message{frame}) {
				ctx.Logger().Error("SPOT_ORDERBOOK_QUEUE_FULL")
			}
		})
	}
}

func (k Keeper) sendSpotBatch(frames []msgsender.Message) bool {
	sender, ok := k.GetIndexerEventManager().(interface {
		SendSpotBatch([]msgsender.Message) bool
	})
	return ok && sender.SendSpotBatch(frames)
}
