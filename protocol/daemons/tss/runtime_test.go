package tss

import (
	"context"
	"testing"
)

func TestDisabledRuntimeDoesNotStartWorkers(t *testing.T) {
	r, e := New(Config{}, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = r.Start(context.Background()); e != nil {
		t.Fatal(e)
	}
	if r.Snapshot().Phase != "disabled" {
		t.Fatal(r.Snapshot())
	}
	if e = r.Close(); e != nil {
		t.Fatal(e)
	}
	if e = r.Close(); e != nil {
		t.Fatal(e)
	}
	if e = r.Start(context.Background()); e == nil {
		t.Fatal("started after close")
	}
}
