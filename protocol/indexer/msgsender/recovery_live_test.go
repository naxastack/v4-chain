package msgsender_test

import (
	"context"
	"cosmossdk.io/log"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/Shopify/sarama"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/indexer"
	manager "github.com/dydxprotocol/v4-chain/protocol/indexer/indexer_manager"
	"github.com/dydxprotocol/v4-chain/protocol/indexer/msgsender"
	"github.com/dydxprotocol/v4-chain/protocol/indexer/recovery"
	"github.com/stretchr/testify/require"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLiveT02KafkaTimeoutRetainsOrderedArchive(t *testing.T) {
	if os.Getenv("NAXA_T02_KAFKA_LIVE") != "1" {
		t.Skip("explicit isolated Kafka required")
	}
	pidPath := os.Getenv("NAXA_T02_KAFKA_PID_FILE")
	pidRaw, e := os.ReadFile(pidPath)
	require.NoError(t, e)
	pid, e := strconv.Atoi(strings.TrimSpace(string(pidRaw)))
	require.NoError(t, e)
	command, e := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	require.NoError(t, e)
	require.Contains(t, string(command), "/t02-services/")
	require.Contains(t, string(command), "kafka.Kafka")
	admin, e := sarama.NewClusterAdmin([]string{"127.0.0.1:9092"}, nil)
	require.NoError(t, e)
	if e = admin.CreateTopic(msgsender.ON_CHAIN_KAFKA_TOPIC, &sarama.TopicDetail{NumPartitions: 2, ReplicationFactor: 1}, false); e != nil {
		if topic, ok := e.(*sarama.TopicError); !ok || topic.Err != sarama.ErrTopicAlreadyExists {
			require.NoError(t, e)
		}
	}
	require.Eventually(t, func() bool {
		topics, e := admin.DescribeTopics([]string{msgsender.ON_CHAIN_KAFKA_TOPIC})
		return e == nil && len(topics) == 1 && len(topics[0].Partitions) > 0 && topics[0].Partitions[0].Leader >= 0
	}, 10*time.Second, 100*time.Millisecond)
	require.NoError(t, admin.Close())
	sender, e := msgsender.NewIndexerMessageSenderKafka(indexer.IndexerFlags{KafkaAddrs: []string{"127.0.0.1:9092"}, MaxRetries: 0}, nil, log.NewNopLogger())
	require.NoError(t, e)
	defer sender.Close()
	archive, e := recovery.Open(t.TempDir(), "t02-kafka-live", 1<<20)
	require.NoError(t, e)
	defer archive.Close()
	for h := int64(0); h < 2; h++ {
		payload, e := proto.Marshal(&manager.IndexerTendermintBlock{Height: uint32(h), Time: time.Unix(h, 0)})
		require.NoError(t, e)
		hash := sha256.Sum256([]byte{byte(h)})
		r := recovery.NewRecord("t02-kafka-live", h, hex.EncodeToString(hash[:]), payload)
		require.NoError(t, archive.Stage(r))
		require.NoError(t, archive.Confirm(h, r.BlockHash))
	}
	require.NoError(t, syscall.Kill(pid, syscall.SIGSTOP))
	defer syscall.Kill(pid, syscall.SIGCONT)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	err := archive.Pump(ctx, nil, func(ctx context.Context, r recovery.Record) error {
		return sender.SendOnchainDataWithAck(ctx, msgsender.Message{Key: []byte(r.Chain), Value: r.Payload})
	}, 2)
	cancel()
	require.True(t, errors.Is(err, context.DeadlineExceeded))
	require.Zero(t, archive.Next())
	require.NoError(t, syscall.Kill(pid, syscall.SIGCONT))
	ctx, cancel = context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	require.NoError(t, archive.Pump(ctx, nil, func(ctx context.Context, r recovery.Record) error {
		return sender.SendOnchainDataWithAck(ctx, msgsender.Message{Key: []byte(r.Chain), Value: r.Payload})
	}, 2))
	require.EqualValues(t, 2, archive.Next())
}
