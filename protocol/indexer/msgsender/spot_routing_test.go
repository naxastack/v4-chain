package msgsender

import (
	"cosmossdk.io/log"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestSpotRouteSurvivesHeader(t *testing.T) {
	m := Message{SpotOffchain: true}.AddHeader(MessageHeader{Key: []byte("test"), Value: []byte("value")})
	require.True(t, m.SpotOffchain)
}

func TestSpotRouteBothSendPaths(t *testing.T) {
	for _, nonblocking := range []bool{false, true} {
		t.Run(map[bool]string{false: "ordinary", true: "nonblocking"}[nonblocking], func(t *testing.T) {
			producer := getMockProducer(t, "to-spot-orderbook", 1, 0)
			sender := NewIndexerMessageSenderKafkaWithProducer(producer, log.NewNopLogger())
			m := Message{SpotOffchain: true, Key: []byte(msgKey), Value: []byte(msgValue)}
			if nonblocking {
				require.Eventually(t, func() bool { return sender.TrySendOffchainData(m) }, time.Second, time.Millisecond)
			} else {
				sender.SendOffchainData(m)
			}
			require.NoError(t, sender.Close())
		})
	}
}
