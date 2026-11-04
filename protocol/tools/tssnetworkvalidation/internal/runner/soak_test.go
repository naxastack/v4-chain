package runner

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

func TestSoakRejectsInvalidAndCanceledBeforeEffects(t *testing.T) {
	dir := t.TempDir()
	for _, o := range []SoakOptions{{StateParent: dir}, {StateParent: dir, Duration: time.Hour, MinSessions: 0}, {StateParent: dir, Duration: 2 * time.Hour, MinSessions: 100}} {
		if _, e := RunSoakValidation(context.Background(), "/missing", o); e == nil {
			t.Fatal("invalid soak admitted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := RunSoakValidation(ctx, "/missing", SoakOptions{StateParent: dir, Duration: 30 * time.Minute, MinSessions: 100}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	files, e := os.ReadDir(dir)
	if e != nil || len(files) != 0 {
		t.Fatal("side effects before admission", e)
	}
}

func TestOwnedSamplerChecksPIDIdentity(t *testing.T) {
	s, e := SampleOwnedProcess(os.Getpid(), "")
	if e != nil || s.RSSBytes == 0 || s.FD == 0 || s.StartTime == "" {
		t.Fatal(s, e)
	}
	if _, e = SampleOwnedProcess(os.Getpid(), s.StartTime+"0"); e == nil {
		t.Fatal("PID reuse accepted")
	}
	if _, e = SampleOwnedProcess(-1, ""); e == nil {
		t.Fatal("invalid PID accepted")
	}
}
