package integration_test

import (
	"context"
	"crypto/rand"
	"naxa.local/tssnetworkvalidation/internal/runner"
	"testing"
	"time"
)

func TestDKGCancelDuringDialAndIdentityRefusal(t *testing.T) {
	b := binary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	p, e := runner.NewDKGPlan(ctx, b, stateParent(t), 3, 2)
	if e != nil {
		t.Fatal(e)
	}
	child, e := runner.StartDKGWorker(ctx, b, p, "A")
	if e != nil {
		t.Fatal(e)
	}
	defer runner.StopAll([]*runner.Process{child})
	time.Sleep(250 * time.Millisecond)
	if e = child.Signal(); e != nil {
		t.Fatal(e)
	}
	r, e := child.Wait(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if r.ExitCode != 5 {
		t.Fatalf("cancelled DKG exit=%d stderr=%s", r.ExitCode, r.Stderr)
	}
	// A fresh session does not make B's home a valid identity for A.
	if _, e = rand.Read(p.Plan.Manifest.SessionID[:]); e != nil {
		t.Fatal(e)
	}
	if e = p.Plan.WriteManifest(); e != nil {
		t.Fatal(e)
	}
	p.Plan.Homes["A"] = p.Plan.Homes["B"]
	child, e = runner.StartDKGWorker(ctx, b, p, "A")
	if e != nil {
		t.Fatal(e)
	}
	defer runner.StopAll([]*runner.Process{child})
	r, e = child.Wait(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if r.ExitCode != 3 {
		t.Fatalf("wrong identity exit=%d", r.ExitCode)
	}
	t.Log("independent cancellation exit=5; wrong identity exit=3; no completed result")
}
func TestDKGCapacityRejectsBeforeStateCreation(t *testing.T) {
	b := binary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, n := range []int{5, 10, 100} {
		if _, e := runner.NewDKGPlan(ctx, b, "/nonexistent-not-created", n, 2); e == nil {
			t.Fatalf("capacity %d accepted", n)
		}
	}
}
