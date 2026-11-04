package admission

import (
	"testing"
	"time"
)

func TestAdmissionBoundaries(t *testing.T) {
	now := time.Now()
	view := AcceptedView{ChainID: "test", TipHeight: 2}
	ref := Ref{Index: 1}
	need := Need{Ref: ref, Size: 10}
	bindings := []Binding{{Need: need, ActualIndex: 1, TxCount: 2}}
	s, err := NewSnapshot(1, 1, view, now, bindings)
	if err != nil {
		t.Fatal(err)
	}
	life := Lifecycle{Enabled: true, Running: true, Generation: 1}
	check := func(at time.Time, want Reason) {
		t.Helper()
		if got := Check(s, life, view, []Need{need}, at, DefaultPolicy()); got != want {
			t.Fatalf("got %s want %s", got, want)
		}
	}
	check(now, Ready)
	check(now.Add(10*time.Second), Ready)
	check(now.Add(10*time.Second+1), Stale)
	check(now.Add(-1), Stale)
	life.Generation = 2
	check(now, GenerationChanged)
	life.Generation = 1
	life.Closed = true
	check(now, NotRunning)
	if Check(nil, Lifecycle{}, view, nil, now, DefaultPolicy()) != Ready {
		t.Fatal("ordinary blocks must not need BTC")
	}
	bindings[0].Size = 20
	life.Closed = false
	check(now, Ready)
	need.Ref.Index = 2
	if Check(s, life, view, []Need{need}, now, DefaultPolicy()) != DataMissing {
		t.Fatal("missing binding")
	}
}

func TestSnapshotRejectsInvalidAndDuplicateBindings(t *testing.T) {
	n := Need{Size: 10}
	for _, bs := range [][]Binding{
		{{Need: n, ActualIndex: 0, TxCount: 0}},
		{{Need: n, ActualIndex: 1, TxCount: 2}},
		{{Need: n, TxCount: 1}, {Need: n, TxCount: 1}},
	} {
		if _, err := NewSnapshot(1, 1, AcceptedView{}, time.Now(), bs); err == nil {
			t.Fatal("invalid snapshot accepted")
		}
	}
}
