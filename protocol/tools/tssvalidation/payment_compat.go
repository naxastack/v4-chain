package tssvalidation

import (
	"github.com/btcsuite/btcd/wire"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
)

const maxMoney = bitcoin.MaxMoney

type FundingUTXO = bitcoin.FundingUTXO
type PaymentPlan = bitcoin.PaymentPlan

func BuildPayment(input FundingUTXO, recipient, change []byte, amountSat, feeSat int64) (PaymentPlan, error) {
	return bitcoin.BuildPayment(input, recipient, change, amountSat, feeSat)
}
func VerifyPayment(p PaymentPlan, tx *wire.MsgTx) error { return bitcoin.VerifyPayment(p, tx) }
func PaymentHash(p PaymentPlan) ([32]byte, error)       { return bitcoin.PaymentHash(p) }
