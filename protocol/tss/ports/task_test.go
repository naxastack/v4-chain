package ports

import "testing"

func TestLocalTaskTransitions(t *testing.T) {
	cases := []struct {
		from, to TaskState
		ok       bool
	}{
		{Discovered, Running, true}, {Running, Prepared, true},
		{Running, Uncertain, true}, {Prepared, Completed, true},
		{Uncertain, Prepared, true}, {Completed, Running, false},
		{Uncertain, Running, false}, {Prepared, Running, false},
		{Discovered, Completed, false},
	}
	for _, c := range cases {
		if ValidTaskTransition(c.from, c.to) != c.ok {
			t.Errorf("transition %v -> %v", c.from, c.to)
		}
	}
}

func TestNextEpoch(t *testing.T) {
	for _, c := range []struct {
		old     uint64
		initial bool
		next    uint64
		ok      bool
	}{
		{0, true, 1, true}, {1, false, 2, true}, {0, false, 0, false}, {1, true, 0, false}, {^uint64(0), false, 0, false},
	} {
		next, err := NextEpoch(c.old, c.initial)
		if (err == nil) != c.ok || next != c.next {
			t.Errorf("epoch %d initial=%v: %d %v", c.old, c.initial, next, err)
		}
	}
}
