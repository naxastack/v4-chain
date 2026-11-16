package app

import (
	"encoding/json"
	"net/http"

	servertypes "github.com/cosmos/cosmos-sdk/server/types"
	"github.com/dydxprotocol/v4-chain/protocol/bitcoin/broadcast"
	bitcoinconfig "github.com/dydxprotocol/v4-chain/protocol/daemons/bitcoin"
)

func (app *App) initBitcoinBroadcast(o servertypes.AppOptions) error {
	c, e := bitcoinconfig.BroadcastConfigFromOptions(o, app.ChainID())
	if e != nil {
		return e
	}
	if !c.Enabled {
		return nil
	}
	broker := broadcast.NewBroker(c.Domain.ChainID, c.Domain.NaxaGenesis, c.Domain.BitcoinGenesis)
	runtime, e := bitcoinconfig.StartPaymentBroadcast(c, broker)
	if e != nil {
		broker.Close()
		return e
	}
	app.paymentBroker = broker
	app.paymentBroadcast = runtime
	return nil
}
func (app *App) BitcoinWithdrawalBroadcastStatus() broadcast.RuntimeStatus {
	return app.paymentBroadcast.Snapshot()
}
func (app *App) serveBitcoinBroadcastStatus(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(app.BitcoinWithdrawalBroadcastStatus())
}
func (app *App) drainBitcoinBroadcast(height int64, hash [32]byte) {
	if app.paymentBroker == nil {
		return
	}
	app.paymentBroker.Drain(height, hash, func(q broadcast.Query) (broadcast.View, error) {
		ctx, e := app.CreateQueryContext(height, false)
		if e != nil {
			return broadcast.View{}, e
		}
		v, e := app.BtcBridgeKeeper.PaymentBroadcastView(ctx.WithBlockHeight(height), q)
		v.NaxaGenesis = app.paymentBroker.GenesisID()
		return v, e
	})
}
