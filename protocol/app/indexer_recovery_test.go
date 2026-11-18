package app_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	dbm "github.com/cometbft/cometbft-db"
	abci "github.com/cometbft/cometbft/abci/types"
	state "github.com/cometbft/cometbft/state"
	"github.com/cosmos/cosmos-sdk/baseapp"
	flags "github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/gogoproto/proto"
	"github.com/dydxprotocol/v4-chain/protocol/indexer"
	"github.com/dydxprotocol/v4-chain/protocol/indexer/recovery"
	testapp "github.com/dydxprotocol/v4-chain/protocol/testutil/app"
	"github.com/stretchr/testify/require"
)

func TestIndexerSDKCommittedHistoryAndAppHashParity(t *testing.T) {
	genesis := testapp.DefaultGenesis()
	makeApp := func(enabled bool) (home string, closeFn func() error, finalize func() (*abci.ResponseFinalizeBlock, error), commit func() (*abci.ResponseCommit, error)) {
		home = t.TempDir()
		options := map[string]interface{}{flags.FlagHome: home, indexer.MsgSenderInstanceForTest: nil, "btc-observer-enabled": false}
		if enabled {
			options[indexer.FlagKafkaConnStr] = "127.0.0.1:1"
			options[indexer.FlagKafkaMaxRetry] = 0
		}
		app := testapp.DefaultTestApp(options, baseapp.SetChainID(genesis.ChainID))
		params := genesis.ConsensusParams.ToProto()
		_, e := app.InitChain(&abci.RequestInitChain{ChainId: genesis.ChainID, InitialHeight: genesis.InitialHeight, AppStateBytes: genesis.AppState, ConsensusParams: &params, Time: genesis.GenesisTime})
		require.NoError(t, e)
		finalize = func() (*abci.ResponseFinalizeBlock, error) {
			return app.FinalizeBlock(&abci.RequestFinalizeBlock{Height: 1, Hash: bytes.Repeat([]byte{1}, 32), Time: genesis.GenesisTime})
		}
		return home, app.Close, finalize, app.Commit
	}
	home, closeApp, finalize, commit := makeApp(true)
	defer closeApp()
	_, closePlain, finalizePlain, commitPlain := makeApp(false)
	defer closePlain()
	response, e := finalize()
	require.NoError(t, e)
	plain, e := finalizePlain()
	require.NoError(t, e)
	require.Equal(t, plain.AppHash, response.AppHash, "retaining history must not alter AppHash")
	require.NoFileExists(t, filepath.Join(home, "data", "indexer-outbox", "0000000001.block"))
	// Use the real CometBFT ABCI result store, independent of local outbox files.
	resultDB := dbm.NewMemDB()
	defer resultDB.Close()
	retained := state.NewStore(resultDB, state.StoreOptions{DiscardABCIResponses: false})
	require.NoError(t, retained.SaveFinalizeBlockResponse(1, response))
	_, e = commit()
	require.NoError(t, e)
	_, e = commitPlain()
	require.NoError(t, e)
	stored, e := retained.LoadFinalizeBlockResponse(1)
	require.NoError(t, e)
	r, e := recovery.ExtractHistory(genesis.ChainID, 1, hex.EncodeToString(bytes.Repeat([]byte{1}, 32)), stored.Events)
	require.NoError(t, e)
	var block struct {
		Payload []byte
		Digest  string
	}
	raw, e := os.ReadFile(filepath.Join(home, "data", "indexer-outbox", "0000000001.block"))
	require.NoError(t, e)
	require.NoError(t, json.Unmarshal(raw, &block))
	require.Equal(t, r.Payload, block.Payload)
	// Genesis events are retained separately in the first actual block.
	initial, e := recovery.ExtractHistory(genesis.ChainID, 0, "", stored.Events)
	require.NoError(t, e)
	archive, e := recovery.Open(t.TempDir(), genesis.ChainID, 1<<20)
	require.NoError(t, e)
	defer archive.Close()
	history := recovery.HistoryFunc(func(_ context.Context, height int64) (recovery.Record, error) {
		return recovery.ExtractHistory(genesis.ChainID, height, r.BlockHash, stored.Events)
	})
	got := []recovery.Record{}
	require.NoError(t, archive.Pump(context.Background(), history, func(_ context.Context, r recovery.Record) error { got = append(got, r); return nil }, 2))
	require.Equal(t, []recovery.Record{initial, r}, got)
	if path := os.Getenv("NAXA_T02_SDK_HISTORY_ARTIFACTS"); path != "" {
		require.NoError(t, os.MkdirAll(path, 0700))
		body, e := json.MarshalIndent(got, "", "  ")
		require.NoError(t, e)
		require.NoError(t, os.WriteFile(filepath.Join(path, "records.json.txt"), body, 0600))
		body, e = proto.Marshal(stored)
		require.NoError(t, e)
		require.NoError(t, os.WriteFile(filepath.Join(path, "finalize-block-result.pb.hex.txt"), []byte(hex.EncodeToString(body)), 0600))
	}
}

// A local archive failure must not turn an external indexing problem into a
// consensus commit failure. Real ENOSPC is exercised independently in recovery.
func TestIndexerArchiveFailureDoesNotStopSDKCommit(t *testing.T) {
	genesis := testapp.DefaultGenesis()
	home := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(home, "data"), 0700))
	require.NoError(t, os.WriteFile(filepath.Join(home, "data", "indexer-outbox"), []byte("not a directory"), 0600))
	options := map[string]interface{}{flags.FlagHome: home, indexer.MsgSenderInstanceForTest: nil, "btc-observer-enabled": false, indexer.FlagKafkaConnStr: "127.0.0.1:1", indexer.FlagKafkaMaxRetry: 0}
	app := testapp.DefaultTestApp(options, baseapp.SetChainID(genesis.ChainID))
	defer app.Close()
	params := genesis.ConsensusParams.ToProto()
	_, e := app.InitChain(&abci.RequestInitChain{ChainId: genesis.ChainID, InitialHeight: genesis.InitialHeight, AppStateBytes: genesis.AppState, ConsensusParams: &params, Time: genesis.GenesisTime})
	require.NoError(t, e)
	response, e := app.FinalizeBlock(&abci.RequestFinalizeBlock{Height: 1, Hash: bytes.Repeat([]byte{1}, 32), Time: genesis.GenesisTime})
	require.NoError(t, e)
	_, e = app.Commit()
	require.NoError(t, e)
	require.EqualValues(t, 1, app.LastBlockHeight())
	_, e = recovery.ExtractHistory(genesis.ChainID, 1, hex.EncodeToString(bytes.Repeat([]byte{1}, 32)), response.Events)
	require.NoError(t, e, "retained history must survive an unavailable outbox")
}
