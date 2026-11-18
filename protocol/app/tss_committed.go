package app

import (
	abci "github.com/cometbft/cometbft/abci/types"
	"github.com/dydxprotocol/v4-chain/protocol/tss/authorization"
)

// Commit publishes only fixed-version public copies after the application
// commit succeeds. Read failures never roll back or fail an already committed
// block, and the application never waits for a signing worker.
func (app *App) Commit() (*abci.ResponseCommit, error) {
	response, err := app.BaseApp.Commit()
	if err != nil {
		return response, err
	}
	id := app.CommitMultiStore().LastCommitID()
	if app.indexerRuntime != nil {
		app.indexerRuntime.committed(id.Version)
	}
	var hash [32]byte
	if len(id.Hash) != 32 {
		return response, nil
	}
	copy(hash[:], id.Hash)
	app.drainBitcoinBroadcast(id.Version, hash)
	if app.tssSigningBroker == nil {
		return response, nil
	}
	app.tssSigningBroker.Drain(id.Version, hash, func(q authorization.Query) (authorization.View, error) {
		ctx, e := app.CreateQueryContext(id.Version, false)
		if e != nil {
			return authorization.View{}, e
		}
		// SDK historical contexts may carry the latest header. All checks use the
		// selected store version's height, never an uncommitted header height.
		ctx = ctx.WithBlockHeight(id.Version)
		v, e := app.BtcBridgeKeeper.SigningView(ctx, q)
		v.Genesis = app.tssSigningBroker.GenesisID()
		return v, e
	})
	return response, nil
}
