//go:build naxa_tss_faulttest

package libp2p

import (
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"sync"
)

type faultHostKey struct {
	Session [32]byte
	Slot    uint16
}

var faultTestHosts sync.Map

func init() {
	observeFaultTestHost = func(h *Host) { faultTestHosts.Store(faultHostKey{h.m.SessionID, h.local}, h) }
	forgetFaultTestHost = func(h *Host) { faultTestHosts.Delete(faultHostKey{h.m.SessionID, h.local}) }
}

// PartitionTestHost exists only with naxa_tss_faulttest, not normal builds.
// It keeps the process and listener alive while cutting traffic both ways.
func PartitionTestHost(session [32]byte, slot uint16, blocked bool) error {
	value, ok := faultTestHosts.Load(faultHostKey{session, slot})
	if !ok {
		return tss.ErrConfig
	}
	h := value.(*Host)
	h.gate.blocked.Store(blocked)
	if blocked {
		for _, id := range h.h.Network().Peers() {
			if e := h.h.Network().ClosePeer(id); e != nil {
				return e
			}
		}
	}
	return nil
}
