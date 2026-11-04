// Package safety is a persistent local recovery fence. It is NOT chain SafetyState
// and cannot pause/unpause funds or erase any on-chain dispute/issuance marker.
package safety

import (
	"encoding/json"
	"errors"
	"github.com/dydxprotocol/v4-chain/bitcoin-observer/store"
)

var ErrRequired = errors.New("local recovery required; no automatic reset")
var key = []byte("recovery/v1/fence")

type Fence struct {
	Reason   string
	Revision uint64
}

func Check(r interface{ Get([]byte) ([]byte, error) }) error {
	raw, e := r.Get(key)
	if e != nil {
		return e
	}
	if raw != nil {
		return ErrRequired
	}
	return nil
}
func Require(tx *store.Tx, reason string, revision uint64) error {
	if tx == nil || reason == "" || len(reason) > 256 {
		return store.ErrConfig
	}
	raw, e := tx.Get(key)
	if e != nil {
		return e
	}
	if raw != nil {
		return nil
	}
	body, e := json.Marshal(Fence{Reason: reason, Revision: revision})
	if e != nil {
		return e
	}
	return tx.Put(key, body)
}
