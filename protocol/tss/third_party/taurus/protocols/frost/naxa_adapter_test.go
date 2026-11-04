package frost

import (
	"bytes"
	"encoding/binary"
	"github.com/taurusgroup/multi-party-sig/pkg/party"
	"github.com/taurusgroup/multi-party-sig/pkg/protocol"
	"github.com/taurusgroup/multi-party-sig/protocols/frost/keygen"
	"testing"
	"time"
)

func TestNaxaDescriptorAndStrictBodies(t *testing.T) {
	ids := make([]party.ID, 3)
	for i := range ids {
		var a [32]byte
		binary.BigEndian.PutUint16(a[30:], uint16(i+1))
		ids[i] = party.ID(string(a[:]))
	}
	handlers := make([]*protocol.MultiHandler, 3)
	descs := make([]SessionDescriptor, 3)
	for i := range handlers {
		h, d, e := NewKeygenSession(ids[i], ids, 1, bytes.Repeat([]byte{1}, 32))
		if e != nil {
			t.Fatal(e)
		}
		handlers[i] = h
		descs[i] = d
		t.Cleanup(h.Stop)
		if d.Protocol != "frost/keygen-threshold" || len(d.SSID) != 64 || d.FinalRound != 3 {
			t.Fatal("wrong SDK descriptor")
		}
		if i > 0 && !bytes.Equal(d.SSID, descs[0].SSID) {
			t.Fatal("SDK sessions disagree")
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	done := map[int]bool{}
	seen := 0
	for len(done) < 3 {
		if time.Now().After(deadline) {
			t.Fatal("DKG did not complete")
		}
		progress := false
		for i, h := range handlers {
			if done[i] {
				continue
			}
			select {
			case m, ok := <-h.Listen():
				progress = true
				if !ok {
					r, e := h.Result()
					if e != nil {
						t.Fatal(e)
					}
					if len(r.(*Config).ChainKey) != 32 {
						t.Fatal("chain missing")
					}
					done[i] = true
					continue
				}
				if m.RoundNumber == 0 {
					t.Fatal("unexpected abort")
				}
				if _, e := keygen.ValidateDKGData(uint16(m.RoundNumber), m.Broadcast, m.Data, 1); e != nil {
					t.Fatalf("native SDK body rejected round=%d broadcast=%v: %v", m.RoundNumber, m.Broadcast, e)
				}
				if _, e := keygen.ValidateDKGData(uint16(m.RoundNumber), m.Broadcast, append(bytes.Clone(m.Data), 0), 1); e == nil {
					t.Fatal("trailing data accepted")
				}
				seen++
				for j, other := range handlers {
					if j != i && m.IsFor(ids[j]) {
						other.Accept(m)
					}
				}
			default:
			}
		}
		if !progress {
			time.Sleep(time.Millisecond)
		}
	}
	if seen < 9 {
		t.Fatalf("incomplete body coverage: %d", seen)
	}
}
