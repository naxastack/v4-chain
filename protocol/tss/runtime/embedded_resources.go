package runtime

import (
	"context"
	"encoding/json"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/bitcoin"
	"github.com/dydxprotocol/v4-chain/protocol/tss/dkg"
	"github.com/dydxprotocol/v4-chain/protocol/tss/maintenance"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
)

func processBudgetExceeded(embedded bool, afterFD, beforeFD, afterG, beforeG int, rss uint64) bool {
	return !embedded && (afterFD > beforeFD || afterG > beforeG || rss > 256<<20)
}
func ownedBudgetExceeded(tasks, connections, streams int, closeMS, limitMS int64) bool {
	return tasks != 0 || connections > 20 || streams > 40 || closeMS > limitMS
}

// Embedded constructors require chain activation. Default standalone constructors
// retain their original process hard limits and independent validation behavior.
func NewEmbeddedDKGWorker(home, node string, m manifest.Manifest, auth []dkg.AuthDescriptor, g ActivationGate) (*DKGWorker, error) {
	if g == nil {
		return nil, tss.ErrConfig
	}
	w, e := NewDKGWorker(home, node, m, auth)
	if e != nil {
		return nil, e
	}
	w.activationGate = g
	w.embedded = true
	return w, nil
}
func NewEmbeddedMaintenanceWorker(home, node string, m manifest.Manifest, h maintenance.History, g ActivationGate) (*MaintenanceWorker, error) {
	if g == nil {
		return nil, tss.ErrConfig
	}
	w, e := NewMaintenanceWorker(home, node, m, h)
	if e != nil {
		return nil, e
	}
	w.activationGate = g
	w.embedded = true
	return w, nil
}

// SigningGate authenticates current committed authorization before a nonce may
// be generated. It must not retain an SDK context or read uncommitted state.
type SigningGate func(context.Context, manifest.Manifest, [32]byte) error

func NewEmbeddedSigningWorker(home, node string, m manifest.Manifest, root [32]byte, g SigningGate) (*SigningWorker, error) {
	if g == nil {
		return nil, tss.ErrAuth
	}
	var payment bitcoin.PaymentV2
	if json.Unmarshal(m.Payment, &payment) != nil || payment.Version != 2 {
		return nil, tss.ErrAuth
	}
	w, e := NewSigningWorker(home, node, m, root)
	if e != nil {
		return nil, e
	}
	w.embedded = true
	w.signingGate = g
	return w, nil
}
