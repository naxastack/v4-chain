package admission

import (
	"testing"
	"time"
)

func TestAdmissionAcceptanceViewAndLifecycleMatrix(t *testing.T) {
	now := time.Now()
	view := AcceptedView{ChainID: "naxa", Genesis: Hash{1}, TipHash: Hash{2}, ViewID: Hash{3}, Rule: 1, TipHeight: 10}
	need := Need{Ref: Ref{Genesis: view.Genesis}, Size: 10}
	snap, e := NewSnapshot(1, 1, view, now, []Binding{{Need: need, TxCount: 1}})
	if e != nil {
		t.Fatal(e)
	}
	life := Lifecycle{Enabled: true, Running: true, Generation: 1}
	if Check(snap, life, view, []Need{need}, now.Add(10*time.Second-time.Nanosecond), DefaultPolicy()) != Ready {
		t.Fatal("10s minus 1ns must remain ready")
	}
	for _, test := range []struct {
		name   string
		change func(*AcceptedView)
	}{
		{"chain", func(v *AcceptedView) { v.ChainID = "other" }},
		{"genesis", func(v *AcceptedView) { v.Genesis[0]++ }},
		{"tip-hash", func(v *AcceptedView) { v.TipHash[0]++ }},
		{"view-id", func(v *AcceptedView) { v.ViewID[0]++ }},
		{"rule", func(v *AcceptedView) { v.Rule++ }},
		{"height", func(v *AcceptedView) { v.TipHeight++ }},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := view
			test.change(&changed)
			if Check(snap, life, changed, []Need{need}, now, DefaultPolicy()) != ViewMismatch {
				t.Fatal("changed view accepted")
			}
		})
	}
	for _, test := range []struct {
		name   string
		change func(*Lifecycle)
		reason Reason
	}{
		{"disabled", func(l *Lifecycle) { l.Enabled = false }, Disabled},
		{"not-started", func(l *Lifecycle) { l.Running = false }, NotRunning},
		{"closed", func(l *Lifecycle) { l.Closed = true }, NotRunning},
		{"generation", func(l *Lifecycle) { l.Generation++ }, GenerationChanged},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := life
			test.change(&changed)
			if Check(snap, changed, view, []Need{need}, now, DefaultPolicy()) != test.reason {
				t.Fatal("lifecycle accepted")
			}
		})
	}
}
