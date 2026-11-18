package msgsender

import (
	"context"
	"github.com/Shopify/sarama"
	"sync"
	"sync/atomic"
	"time"
)

const offchainPendingLimit int64 = 8 << 20

func OffchainMessageSize(m Message) int64 {
	size := int64(len(m.Value) + len(m.Key) + 256)
	for _, h := range m.Headers {
		size += int64(len(h.Key) + len(h.Value) + 64)
	}
	return size
}

type spotBatch struct {
	messages []Message
	size     int64
}
type spotSpool struct {
	mu      sync.Mutex
	closed  bool
	bytes   atomic.Int64
	queue   chan spotBatch
	done    chan struct{}
	current func() *IndexerMessageSenderKafka
}

func newSpotSpool(ctx context.Context, current func() *IndexerMessageSenderKafka) *spotSpool {
	p := &spotSpool{queue: make(chan spotBatch, 8192), done: make(chan struct{}), current: current}
	go p.run(ctx)
	return p
}
func (p *spotSpool) close() { p.mu.Lock(); p.closed = true; p.mu.Unlock() }
func (p *spotSpool) enqueue(messages []Message, sender *IndexerMessageSenderKafka) bool {
	if !p.mu.TryLock() {
		return false
	}
	defer p.mu.Unlock()
	if p.closed || len(messages) == 0 || len(messages) > 8194 {
		return false
	}
	var size int64
	for _, m := range messages {
		n := OffchainMessageSize(m)
		if !m.SpotOffchain || n > 4<<20 {
			return false
		}
		size += n
		if size > 4<<20 {
			return false
		}
	}
	reserved := p.bytes.Add(size)
	producerPending := int64(0)
	if sender != nil {
		producerPending = sender.offchainBytes.Load()
	}
	if reserved+producerPending > offchainPendingLimit {
		p.bytes.Add(-size)
		return false
	}
	// Callers may reuse their slices after returning; only immutable bounded copies leave the owner.
	copied := make([]Message, len(messages))
	for i, m := range messages {
		m.Key = append([]byte(nil), m.Key...)
		m.Value = append([]byte(nil), m.Value...)
		headers := make([]sarama.RecordHeader, len(m.Headers))
		for j, h := range m.Headers {
			headers[j] = sarama.RecordHeader{Key: append([]byte(nil), h.Key...), Value: append([]byte(nil), h.Value...)}
		}
		m.Headers = headers
		m.spotQueued = true
		copied[i] = m
	}
	select {
	case p.queue <- spotBatch{copied, size}:
		return true
	default:
		p.bytes.Add(-size)
		return false
	}
}
func (p *spotSpool) run(ctx context.Context) {
	defer close(p.done)
	defer func() {
		for {
			select {
			case batch := <-p.queue:
				p.bytes.Add(-batch.size)
			default:
				return
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case batch := <-p.queue:
			remaining := batch.size
			for _, m := range batch.messages {
				for {
					if ctx.Err() != nil {
						p.bytes.Add(-remaining)
						return
					}
					if sender := p.current(); sender != nil && sender.TrySendOffchainData(m) {
						break
					}
					select {
					case <-ctx.Done():
						p.bytes.Add(-remaining)
						return
					case <-time.After(time.Millisecond):
					}
				}
				n := OffchainMessageSize(m)
				p.bytes.Add(-n)
				remaining -= n
			}
		}
	}
}
func (s *LazyKafkaSender) SendSpotBatch(messages []Message) bool {
	s.mu.Lock()
	closed := s.closed
	sender := s.sender
	p := s.spot
	s.mu.Unlock()
	return !closed && p != nil && p.enqueue(messages, sender)
}
