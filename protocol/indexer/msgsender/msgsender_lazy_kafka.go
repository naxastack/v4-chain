package msgsender

import (
	"context"
	"errors"
	"sync"
	"time"

	"cosmossdk.io/log"
	"github.com/Shopify/sarama"
	"github.com/dydxprotocol/v4-chain/protocol/indexer"
)

// LazyKafkaSender keeps broker availability out of node construction. Durable
// on-chain delivery is owned by recovery.Archive; off-chain data remains ephemeral.
type LazyKafkaSender struct {
	mu     sync.Mutex
	sender *IndexerMessageSenderKafka
	flags  indexer.IndexerFlags
	logger log.Logger
	cancel context.CancelFunc
	done   chan struct{}
	closed bool
	spot   *spotSpool
}

func NewLazyKafkaSender(flags indexer.IndexerFlags, logger log.Logger) *LazyKafkaSender {
	ctx, cancel := context.WithCancel(context.Background())
	s := &LazyKafkaSender{flags: flags, logger: logger, cancel: cancel, done: make(chan struct{})}
	s.spot = newSpotSpool(ctx, s.current)
	go s.connect(ctx)
	return s
}
func (s *LazyKafkaSender) connect(ctx context.Context) {
	defer close(s.done)
	for {
		if ctx.Err() != nil {
			return
		}
		cfg := sarama.NewConfig()
		cfg.ChannelBufferSize = 16
		cfg.Net.DialTimeout = time.Second
		cfg.Net.ReadTimeout = time.Second
		cfg.Net.WriteTimeout = time.Second
		cfg.Metadata.Retry.Max = 0
		sender, e := NewIndexerMessageSenderKafka(s.flags, cfg, s.logger)
		if e == nil {
			s.mu.Lock()
			if s.closed {
				s.mu.Unlock()
				sender.Close()
				return
			}
			sender.pendingSpool = &s.spot.bytes
			s.sender = sender
			s.mu.Unlock()
			return
		}
		s.logger.Error("INDEXER_KAFKA_CONNECT_RETRY", "error", e)
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}
func (s *LazyKafkaSender) Enabled() bool { return true }
func (s *LazyKafkaSender) current() *IndexerMessageSenderKafka {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	return s.sender
}
func (s *LazyKafkaSender) SendOnchainDataWithAck(ctx context.Context, m Message) error {
	sender := s.current()
	if sender == nil {
		return errors.New("indexer Kafka not connected; durable block retained")
	}
	return sender.SendOnchainDataWithAck(ctx, m)
}
func (s *LazyKafkaSender) SendOnchainData(m Message) {
	s.logger.Error("INDEXER_UNARCHIVED_ONCHAIN_REJECTED")
}
func (s *LazyKafkaSender) SendOffchainData(m Message) {
	if m.SpotOffchain {
		if !s.SendSpotBatch([]Message{m}) {
			s.logger.Error("INDEXER_SPOT_BACKPRESSURE")
		}
		return
	}
	if sender := s.current(); sender != nil {
		if !sender.TrySendOffchainData(m) {
			s.logger.Error("INDEXER_OFFCHAIN_BACKPRESSURE")
		}
	} else {
		s.logger.Error("INDEXER_OFFCHAIN_UNAVAILABLE")
	}
}
func (s *LazyKafkaSender) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	s.spot.close()
	s.cancel()
	sender := s.sender
	s.mu.Unlock()
	<-s.spot.done
	<-s.done
	if sender != nil {
		return sender.Close()
	}
	return nil
}
