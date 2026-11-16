package authorization

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestBrokerRequiresActualCommittedPublication(t *testing.T) {
	b := NewBroker("chain", [32]byte{1})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, e := b.ReadCommitted(ctx, Query{}); e == nil {
		t.Fatal("unpublished state trusted")
	}
	if n := b.Drain(1, [32]byte{2}, func(Query) (View, error) { return View{ChainID: "wrong"}, nil }); n != 0 {
		t.Fatal("cancelled request consumed")
	}
}
func TestBrokerCopiesAndRejectsRegression(t *testing.T) {
	b := NewBroker("chain", [32]byte{1})
	done := make(chan error, 1)
	for _, height := range []int64{2, 1} {
		go func() { _, e := b.ReadCommitted(context.Background(), Query{}); done <- e }()
		deadline := time.Now().Add(time.Second)
		for b.Pending() == 0 && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		b.Drain(height, [32]byte{byte(height)}, func(Query) (View, error) { return View{ChainID: "chain", Genesis: [32]byte{1}}, nil })
		e := <-done
		if (height == 2) != (e == nil) {
			t.Fatal(height, e)
		}
	}
	b.Close()
	if _, e := b.ReadCommitted(context.Background(), Query{}); e == nil {
		t.Fatal("closed broker")
	}
}

func TestWatermarkSurvivesRestart(t *testing.T) {
	home := t.TempDir()
	if e := os.Chmod(home, 0700); e != nil {
		t.Fatal(e)
	}
	w, e := OpenWatermark(home, "chain", [32]byte{1})
	if e != nil {
		t.Fatal(e)
	}
	v := View{ChainID: "chain", Genesis: [32]byte{1}, Height: 10, CommitID: [32]byte{3}}
	if e = w.Check(v); e != nil {
		t.Fatal(e)
	}
	if e = w.Close(); e != nil {
		t.Fatal(e)
	}
	w, e = OpenWatermark(home, "chain", [32]byte{1})
	if e != nil {
		t.Fatal(e)
	}
	defer w.Close()
	v.Height = 9
	if w.Check(v) == nil {
		t.Fatal("restart accepted chain rollback")
	}
	v.Height = 10
	v.CommitID[0] ^= 1
	if w.Check(v) == nil {
		t.Fatal("same height different commitment")
	}
}

func TestCommittedReadPanicDoesNotEscapeCommitDrain(t *testing.T) {
	b := NewBroker("chain", [32]byte{1})
	result := make(chan error, 1)
	go func() { _, e := b.ReadCommitted(context.Background(), Query{}); result <- e }()
	deadline := time.Now().Add(time.Second)
	for b.Pending() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	b.Drain(1, [32]byte{2}, func(Query) (View, error) { panic("corrupt read") })
	if e := <-result; e == nil {
		t.Fatal("corrupt query accepted")
	}
}
