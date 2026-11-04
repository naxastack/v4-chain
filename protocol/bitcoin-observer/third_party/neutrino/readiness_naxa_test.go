package neutrino

import (
	"sync/atomic"
	"testing"
)

func TestNaxaReadinessRejectsAbsentSyncPeerAndStoppedService(t *testing.T) {
	var missing *ChainService
	if missing.NaxaSyncReady() {
		t.Fatal("nil service ready")
	}
	s := &ChainService{}
	if s.NaxaSyncReady() {
		t.Fatal("uninitialized service ready")
	}
	s.blockManager = &blockManager{}
	// IsCurrent may accept a cached tip with no sync peer. Our added guard must
	// reject this case before touching an uninitialized header database.
	if s.NaxaSyncReady() {
		t.Fatal("no sync peer ready")
	}
	atomic.StoreInt32(&s.shutdown, 1)
	if s.NaxaSyncReady() {
		t.Fatal("stopped service ready")
	}
}
