package msgsender

import (
	"context"
	"cosmossdk.io/log"
	"github.com/Shopify/sarama"
	"github.com/Shopify/sarama/mocks"
	"github.com/dydxprotocol/v4-chain/protocol/indexer"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestDeliveryReceiptUsesActualKafkaResult(t *testing.T) {
	sender := NewIndexerMessageSenderKafkaWithProducer(getMockProducer(t, ON_CHAIN_KAFKA_TOPIC, 1, 1), log.NewNopLogger())
	defer sender.Close()
	message := Message{Key: []byte(msgKey), Value: []byte(msgValue)}
	require.NoError(t, sender.SendOnchainDataWithAck(context.Background(), message))
	require.ErrorIs(t, sender.SendOnchainDataWithAck(context.Background(), message), produceError)
}
func TestDeliveryReceiptLateSuccessDoesNotBlockClose(t *testing.T) {
	cfg := mocks.NewTestConfig()
	cfg.Producer.Return.Successes = true
	producer := mocks.NewAsyncProducer(t, cfg)
	producer.ExpectInputWithMessageCheckerFunctionAndSucceed(func(_ *sarama.ProducerMessage) error { time.Sleep(100 * time.Millisecond); return nil })
	sender := NewIndexerMessageSenderKafkaWithProducer(producer, log.NewNopLogger())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, sender.SendOnchainDataWithAck(ctx, Message{Value: []byte("fixture")}), context.DeadlineExceeded)
	require.NoError(t, sender.Close())
}
func TestLazyKafkaUnavailableDoesNotBlockStartupOrCancel(t *testing.T) {
	started := time.Now()
	sender := NewLazyKafkaSender(indexer.IndexerFlags{KafkaAddrs: []string{"127.0.0.1:1"}}, log.NewNopLogger())
	require.Less(t, time.Since(started), 100*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.Error(t, sender.SendOnchainDataWithAck(ctx, Message{}))
	require.NoError(t, sender.Close())
	require.Less(t, time.Since(started), 5*time.Second)
}

func TestOffchainBudgetRejectsOversizeAndReleasesActualDelivery(t *testing.T) {
	sender := NewIndexerMessageSenderKafkaWithProducer(getMockProducer(t, OFF_CHAIN_KAFKA_TOPIC, 1, 0), log.NewNopLogger())
	require.False(t, sender.TrySendOffchainData(Message{Value: make([]byte, 4<<20)}))
	require.Zero(t, sender.offchainBytes.Load())
	require.Eventually(t, func() bool { return sender.TrySendOffchainData(Message{Key: []byte(msgKey), Value: []byte(msgValue)}) }, time.Second, time.Millisecond)
	require.NoError(t, sender.Close())
	require.Zero(t, sender.offchainBytes.Load())
}
