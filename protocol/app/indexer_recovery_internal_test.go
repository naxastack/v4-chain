package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	abci "github.com/cometbft/cometbft/abci/types"
	coretypes "github.com/cometbft/cometbft/rpc/core/types"
	cmttypes "github.com/cometbft/cometbft/types"
	sdkclient "github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/gogoproto/proto"
	manager "github.com/dydxprotocol/v4-chain/protocol/indexer/indexer_manager"
	"github.com/dydxprotocol/v4-chain/protocol/indexer/recovery"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

type indexerHistoryRPC struct {
	sdkclient.CometRPC
	committed  int64
	blockCalls int
	record     recovery.Record
}

func (f *indexerHistoryRPC) ABCIInfo(context.Context) (*coretypes.ResultABCIInfo, error) {
	return &coretypes.ResultABCIInfo{Response: abci.ResponseInfo{LastBlockHeight: f.committed}}, nil
}
func (f *indexerHistoryRPC) Block(_ context.Context, height *int64) (*coretypes.ResultBlock, error) {
	f.blockCalls++
	hash, _ := hex.DecodeString(f.record.BlockHash)
	return &coretypes.ResultBlock{BlockID: cmttypes.BlockID{Hash: hash}, Block: &cmttypes.Block{Header: cmttypes.Header{ChainID: f.record.Chain, Height: *height}}}, nil
}
func (f *indexerHistoryRPC) BlockResults(_ context.Context, height *int64) (*coretypes.ResultBlockResults, error) {
	event, e := recovery.HistoryEvent(f.record)
	return &coretypes.ResultBlockResults{Height: *height, FinalizeBlockEvents: []abci.Event{event}}, e
}
func TestIndexerRecoveryCannotReadUncommittedBlockResults(t *testing.T) {
	payload, e := proto.Marshal(&manager.IndexerTendermintBlock{Height: 1, Time: time.Unix(1, 0)})
	require.NoError(t, e)
	hash := sha256.Sum256([]byte("block"))
	record := recovery.NewRecord("chain", 1, hex.EncodeToString(hash[:]), payload)
	rpc := &indexerHistoryRPC{record: record}
	runtime := &nodeIndexerRuntime{}
	history := runtime.bindHistory(sdkclient.Context{Client: rpc})
	_, e = history.Read(context.Background(), 1)
	require.ErrorIs(t, e, recovery.ErrMissing)
	require.Zero(t, rpc.blockCalls, "retained results are not a commit certificate")
	rpc.committed = 1
	restored, e := history.Read(context.Background(), 1)
	require.NoError(t, e)
	require.Equal(t, record, restored)
}
