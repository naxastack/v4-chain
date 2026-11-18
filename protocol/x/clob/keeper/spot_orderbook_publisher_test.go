package keeper

import (
	"github.com/dydxprotocol/v4-chain/protocol/indexer/msgsender"
	sdktest "github.com/dydxprotocol/v4-chain/protocol/testutil/sdk"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestSpotPublisherSequenceAndEpoch(t *testing.T) {
	t.Setenv("NAXA_SPOT_ORDERBOOK_ENABLED", "1")
	t.Setenv("NAXA_SPOT_PUBLISHER_ID", "node1")
	t.Setenv("NAXA_SPOT_MARKETS", "100")
	p := newSpotOrderbookPublisher()
	require.NotNil(t, p)
	ctx, _, _ := sdktest.NewSdkContextWithMultistore()
	ctx = ctx.WithChainID("t05-test").WithBlockHeight(9).WithBlockTime(time.Unix(100, 123456789))
	p.emit(ctx, 100, "delta", msgsender.Message{Value: []byte("dropped")}, nil, func(msgsender.Message) {})
	var got msgsender.Message
	p.emit(ctx, 100, "heartbeat", msgsender.Message{}, nil, func(m msgsender.Message) { got = m })
	headers := map[string]string{}
	for _, h := range got.Headers {
		headers[string(h.Key)] = string(h.Value)
	}
	require.True(t, got.SpotOffchain)
	require.Equal(t, "2", headers["naxa-spot-sequence"])
	require.Equal(t, "t05-test", headers["naxa-spot-chainId"])
	require.Equal(t, "1970-01-01T00:01:40.123Z", headers["naxa-spot-blockTime"])
	other := newSpotOrderbookPublisher()
	require.NotEqual(t, p.epoch, other.epoch)
	sent := false
	p.emit(ctx, 101, "delta", msgsender.Message{}, nil, func(msgsender.Message) { sent = true })
	require.False(t, sent)
}
func TestSpotPublisherRequiresExplicitConfiguration(t *testing.T) {
	t.Setenv("NAXA_SPOT_ORDERBOOK_ENABLED", "")
	require.Nil(t, newSpotOrderbookPublisher())
	t.Setenv("NAXA_SPOT_ORDERBOOK_ENABLED", "1")
	t.Setenv("NAXA_SPOT_PUBLISHER_ID", "node1")
	t.Setenv("NAXA_SPOT_MARKETS", "100,100")
	require.Nil(t, newSpotOrderbookPublisher())
}
