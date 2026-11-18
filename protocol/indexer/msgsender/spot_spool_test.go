package msgsender

import (
	"cosmossdk.io/log"
	"github.com/Shopify/sarama"
	"github.com/Shopify/sarama/mocks"
	"github.com/dydxprotocol/v4-chain/protocol/indexer"
	"github.com/stretchr/testify/require"
	"sync/atomic"
	"testing"
	"time"
)

func TestSpotSnapshotBurstDoesNotLoseFrames(t *testing.T) {
	var received atomic.Int64
	cfg := mocks.NewTestConfig()
	cfg.Producer.Return.Successes = true
	producer := mocks.NewAsyncProducer(t, cfg)
	for i := 0; i < 32; i++ {
		producer.ExpectInputWithMessageCheckerFunctionAndSucceed(func(m *sarama.ProducerMessage) error {
			require.Equal(t, "to-spot-orderbook", m.Topic)
			received.Add(1)
			return nil
		})
	}
	kafka := NewIndexerMessageSenderKafkaWithProducer(producer, log.NewNopLogger())
	lazy := NewLazyKafkaSender(indexer.IndexerFlags{KafkaAddrs: []string{"127.0.0.1:1"}}, log.NewNopLogger())
	defer lazy.Close()
	for i := 0; i < 32; i++ {
		lazy.SendOffchainData(Message{SpotOffchain: true, Key: []byte(msgKey), Value: []byte(msgValue)})
	}
	lazy.mu.Lock()
	kafka.pendingSpool = &lazy.spot.bytes
	lazy.sender = kafka
	lazy.mu.Unlock()
	require.Eventually(t, func() bool { return received.Load() == 32 }, 2*time.Second, time.Millisecond)
}

func TestSpotBatchAdmissionIsAtomicAndBounded(t *testing.T) {
	lazy := NewLazyKafkaSender(indexer.IndexerFlags{KafkaAddrs: []string{"127.0.0.1:1"}}, log.NewNopLogger())
	defer lazy.Close()
	before := lazy.spot.bytes.Load()
	require.False(t, lazy.SendSpotBatch([]Message{{SpotOffchain: true, Value: make([]byte, 4<<20)}}))
	require.Equal(t, before, lazy.spot.bytes.Load())
	require.False(t, lazy.SendSpotBatch([]Message{{SpotOffchain: true}, {SpotOffchain: false}}))
	require.Equal(t, before, lazy.spot.bytes.Load())
	require.True(t, lazy.SendSpotBatch([]Message{{SpotOffchain: true, Value: []byte("accepted")}}))
	require.Greater(t, lazy.spot.bytes.Load(), int64(0))
}
