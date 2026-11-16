package consensus

import (
	"time"

	"github.com/cometbft/cometbft/p2p"
)

// startRoutine serializes registration against shutdown before Wait begins.
func (conR *Reactor) startRoutine(fn func()) bool {
	conR.routinesMu.Lock()
	defer conR.routinesMu.Unlock()
	if conR.routinesStopping || !conR.IsRunning() {
		return false
	}
	conR.routinesWG.Add(1)
	go func() {
		defer conR.routinesWG.Done()
		fn()
	}()
	return true
}

// BaseService.Quit closes after OnStop, so join must use an independent signal.
func (conR *Reactor) stopRoutineAdmission() {
	conR.routinesMu.Lock()
	defer conR.routinesMu.Unlock()
	if !conR.routinesStopping {
		conR.routinesStopping = true
		close(conR.routinesStop)
	}
}

func (conR *Reactor) waitPeer(peer p2p.Peer, delay time.Duration) bool {
	var peerQuit <-chan struct{}
	if peer != nil {
		peerQuit = peer.Quit()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-conR.routinesStop:
		return false
	case <-peerQuit:
		return false
	case <-timer.C:
		return conR.IsRunning() && (peer == nil || peer.IsRunning())
	}
}
