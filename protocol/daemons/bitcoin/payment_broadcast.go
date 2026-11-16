package bitcoin

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/btcsuite/btcd/chaincfg/chainhash"
)

const WithdrawalBroadcastEnabled = "btc-withdrawal-broadcast-enabled"

// PaymentBroadcaster submits one already-signed transaction. It has no consensus effect.
type PaymentBroadcaster interface {
	Submit(ctx context.Context, raw []byte) (chainhash.Hash, error)
}

type BroadcastStatus struct {
	TxID     chainhash.Hash
	Attempts int
	Class    string
}

// RunPaymentBroadcast makes one time-bounded attempt per supplied transaction.
// The caller must first load the committed Signed result and validate its
// payment contract. This function neither queries that state nor schedules
// itself from the node flag. Production relay admission is separate; the live
// regtest fixture can instead broadcast the queried result through isolated Core.
// Any later retry must reuse the same signed payment, not request a new signature.
// A missing broadcaster, a lost response, or an already-known transaction does not change chain state.
func RunPaymentBroadcast(ctx context.Context, enabled bool, raws [][]byte, broadcaster PaymentBroadcaster) []BroadcastStatus {
	out := make([]BroadcastStatus, 0, len(raws))
	if !enabled || broadcaster == nil {
		for range raws {
			out = append(out, BroadcastStatus{Class: "closed"})
		}
		return out
	}
	for _, raw := range raws {
		status := BroadcastStatus{Attempts: 1}
		submit, cancel := context.WithTimeout(ctx, 2*time.Second)
		id, e := broadcaster.Submit(submit, raw)
		cancel()
		status.TxID = id
		switch {
		case e == nil:
			status.Class = "submitted"
		case errors.Is(e, context.DeadlineExceeded) || errors.Is(submit.Err(), context.DeadlineExceeded):
			status.Class = "timeout"
		case strings.Contains(strings.ToLower(e.Error()), "already"):
			status.Class = "exists"
		default:
			status.Class = "unavailable"
		}
		out = append(out, status)
	}
	return out
}
