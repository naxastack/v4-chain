package app

import "github.com/dydxprotocol/v4-chain/bitcoin-observer/outbox"

// SetBitcoinSubmissionTransport installs explicitly configured SDK authority.
// Normal node startup has none; callers may continue using permissionless CLI.
func (app *App) SetBitcoinSubmissionTransport(transport outbox.Transport) error {
	return app.bitcoinObserver.SetSubmissionTransport(transport)
}
