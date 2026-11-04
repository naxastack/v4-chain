package protocol_test

import (
	"github.com/taurusgroup/multi-party-sig/pkg/math/curve"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"github.com/taurusgroup/multi-party-sig/protocols/frost"
	"testing"
	"time"
)

func activeHandler(t *testing.T) *protocol.MultiHandler {
	t.Helper()
	ids := []party.ID{"a", "b", "c"}
	h, e := protocol.NewMultiHandler(frost.Keygen(curve.Secp256k1{}, ids[0], ids, 1), []byte("stop-test"))
	if e != nil {
		t.Fatal(e)
	}
	return h
}
func TestNaxaStopActive(t *testing.T) {
	h := activeHandler(t)
	h.Stop()
	deadline := time.After(100 * time.Millisecond)
	for {
		select {
		case _, ok := <-h.Listen():
			if !ok {
				if _, e := h.Result(); e == nil {
					t.Fatal("cancel succeeded")
				}
				return
			}
		case <-deadline:
			t.Fatal("active Stop did not close SDK output")
		}
	}
}
func TestNaxaStopTerminalIsIdempotent(t *testing.T) {
	h := activeHandler(t)
	first := <-h.Listen()
	abort := *first
	abort.From = "b"
	abort.RoundNumber = 0
	abort.Data = []byte("test abort")
	h.Accept(&abort)
	defer func() {
		if recover() != nil {
			t.Fatal("terminal Stop panicked")
		}
	}()
	h.Stop()
	h.Stop()
}
