package tssvalidation

import (
	"bytes"
	"errors"
	"sync"

	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/taproot"
)

// ErrResourceBudget denotes a fail-closed experiment resource limit.
var ErrResourceBudget = errors.New("resource budget exceeded")

// The ledger contains public session IDs only. Never evict a terminal ID to
// make room: process restart is required at capacity. This is not persistence.
type sessionLedger struct {
	mu       sync.Mutex
	limit    int
	terminal map[[32]byte]bool
}

func newSessionLedger(limit int) *sessionLedger {
	if limit <= 0 || limit > 4096 {
		limit = 4096
	}
	return &sessionLedger{limit: limit, terminal: map[[32]byte]bool{}}
}

var processSessions = newSessionLedger(4096)

func (l *sessionLedger) reserve(binding []byte) (func(), error) {
	if len(binding) != 32 {
		return nil, errSession
	}
	var id [32]byte
	copy(id[:], binding)
	l.mu.Lock()
	if _, ok := l.terminal[id]; ok {
		l.mu.Unlock()
		return nil, errSession
	}
	if len(l.terminal) >= l.limit {
		l.mu.Unlock()
		return nil, ErrResourceBudget
	}
	l.terminal[id] = false
	l.mu.Unlock()
	var once sync.Once
	return func() { once.Do(func() { l.mu.Lock(); l.terminal[id] = true; l.mu.Unlock() }) }, nil
}
func checkSessionBudget(deliveries, size, queued, total int) error {
	if deliveries < 0 || size < 0 || queued < 0 || total < 0 || deliveries > 1024 || size > 16*1024 || queued > 64 || total > 1024*1024 {
		return ErrResourceBudget
	}
	return nil
}
func collectSignatures(results map[party.ID]interface{}, ids []party.ID, key, msg [32]byte) ([64]byte, error) {
	var zero, result [64]byte
	if ValidatePartyIDs(ids) != nil {
		return zero, errInvalid
	}
	for i, id := range ids {
		sig, ok := results[id].(taproot.Signature)
		if !ok || len(sig) != 64 {
			return zero, errSession
		}
		if i == 0 {
			copy(result[:], sig)
		} else if !bytes.Equal(result[:], sig) {
			return zero, errSession
		}
	}
	pk, e := schnorr.ParsePubKey(key[:])
	if e != nil {
		return zero, errInvalid
	}
	sig, e := schnorr.ParseSignature(result[:])
	if e != nil || !sig.Verify(msg[:], pk) {
		return zero, errors.New("invalid signature")
	}
	return result, nil
}
