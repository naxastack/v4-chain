package neutrino

import "sync/atomic"

// NaxaSyncReady strengthens the existing read-only IsCurrent result for the
// embedded regtest observer. Upstream may consider no sync peer current; this
// method additionally requires a connected, handshaken sync peer. It creates
// no peer query, subscription, background worker or replacement sync logic.
// This is a local readiness sample, not a proof of Bitcoin network consensus.
func (s *ChainService) NaxaSyncReady() bool {
	if s == nil || s.blockManager == nil || atomic.LoadInt32(&s.shutdown) != 0 {
		return false
	}
	p := s.blockManager.SyncPeer()
	if p == nil || !p.Connected() || !p.VersionKnown() || !p.VerAckReceived() {
		return false
	}
	return s.IsCurrent() && p.Connected() && atomic.LoadInt32(&s.shutdown) == 0
}
