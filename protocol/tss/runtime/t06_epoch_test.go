package runtime

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"testing"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/keystore"
	"github.com/dydxprotocol/v4-chain/protocol/tss/manifest"
)

// Endpoint closure is tested at the actual protocol boundary. The live-host
// bidirectional gate and reconnection test lives in transport/libp2p.
func TestT06MaintenanceEndpointDisconnect(t *testing.T) {
	if os.Getenv("NAXA_TSS_T06_INTEGRATION") != "1" {
		t.Skip("explicit fault processes required")
	}
	for _, stage := range []string{"connected-before-protocol", "prepared-before-send", "before-activate"} {
		t.Run(stage, func(t *testing.T) {
			m, h, jobs := epochFixture(t)
			old, e := h.Current()
			if e != nil {
				t.Fatal(e)
			}
			m.Operation = manifest.Refresh
			m.Old = m.Next
			m.OldEpoch = 1
			m.NextEpoch = 2
			m.RootPoint = old.RootPoint[:]
			m.ChainCode = old.ChainCode[:]
			if _, e = rand.Read(m.SessionID[:]); e != nil {
				t.Fatal(e)
			}
			for i := range m.Participants {
				m.Participants[i].OldDealer = true
				m.Participants[i].OldSlot = m.Participants[i].NextSlot
			}
			saveEpochManifest(t, m, jobs, "t06-disconnect")
			jobs[0].Pause = stage
			jobs[0].Fault = "disconnect"
			var children []*faultChild
			for _, job := range jobs {
				children = append(children, startEpochChild(t, job))
			}
			epochNotice(t, children[0], stage)
			var active MaintenanceSummary
			if stage == "before-activate" {
				if e = json.Unmarshal(epochNotice(t, children[1], "ready"), &active); e != nil {
					t.Fatal(e)
				}
				epochNotice(t, children[2], "ready")
			}
			if code := stopFaultChild(t, children[0], false); code != 5 {
				t.Fatalf("disconnect exit=%d", code)
			}
			for _, c := range children[1:] {
				if code := stopFaultChild(t, c, false); code == 90 {
					t.Fatal("resource cleanup failed")
				}
			}
			if _, e = os.Stat(jobs[0].Notice + "-ready.json"); !errors.Is(e, os.ErrNotExist) {
				t.Fatal("disconnected node reported ready")
			}
			s, e := keystore.Open(jobs[0].Home)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			if e = s.RecoverEpochs(); e != nil {
				t.Fatal(e)
			}
			if e = s.RecoverOperations(); e != nil {
				t.Fatal(e)
			}
			if e = s.ReserveSign(old.RootID, 1, [32]byte{55}, [32]byte{66}); e == nil {
				t.Fatal("interrupted epoch resumed old signing")
			}
			if stage == "before-activate" {
				cert := active.History.Steps[len(active.History.Steps)-1]
				if e = s.ActivateEpoch(cert); e != nil {
					t.Fatal(e)
				}
				if e = s.ActivateEpoch(cert); e != nil {
					t.Fatal("original certificate replay not idempotent", e)
				}
				current, _, e := s.LoadCurrent(old.RootID, jobs[0].Node)
				if e != nil {
					t.Fatal(e)
				}
				next, e := current.Current()
				if e != nil || next.Epoch != 2 || next.RootPoint != old.RootPoint || next.ChainCode != old.ChainCode {
					t.Fatal("recovery changed root/epoch", e)
				}
				if e = s.ReserveSign(old.RootID, 1, [32]byte{77}, [32]byte{88}); !errors.Is(e, tss.ErrConflict) {
					if e == nil {
						t.Fatal("old epoch allowed after activation")
					}
				}
			}
		})
	}
}
