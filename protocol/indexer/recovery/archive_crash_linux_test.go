package recovery

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// SIGKILL releases the OS file lock without running Close or test cleanup.
func TestArchiveProcessCrashWindows(t *testing.T) {
	if phase := os.Getenv("NAXA_T02_ARCHIVE_CRASH_CHILD"); phase != "" {
		dir := os.Getenv("NAXA_T02_ARCHIVE_CRASH_DIR")
		a, e := Open(dir, "test-chain", 1<<20)
		require.NoError(t, e)
		r := record(t, 0)
		require.NoError(t, a.Stage(r))
		if phase != "staged" {
			require.NoError(t, a.Confirm(0, r.BlockHash))
		}
		if phase == "acked" {
			require.NoError(t, os.WriteFile(filepath.Join(dir, "broker-accepted"), r.Payload, 0600))
		}
		require.NoError(t, os.WriteFile(filepath.Join(dir, "ready"), []byte(phase), 0600))
		select {}
	}
	for _, phase := range []string{"staged", "committed", "acked"} {
		t.Run(phase, func(t *testing.T) {
			dir := t.TempDir()
			exe, e := os.Executable()
			require.NoError(t, e)
			child := exec.Command(exe, "-test.run=^TestArchiveProcessCrashWindows$", "-test.timeout=30s")
			child.Env = append(os.Environ(), "NAXA_T02_ARCHIVE_CRASH_CHILD="+phase, "NAXA_T02_ARCHIVE_CRASH_DIR="+dir)
			require.NoError(t, child.Start())
			waited := false
			defer func() {
				if !waited {
					_ = child.Process.Kill()
					_ = child.Wait()
				}
			}()
			require.Eventually(t, func() bool { _, e := os.Stat(filepath.Join(dir, "ready")); return e == nil }, 10*time.Second, 10*time.Millisecond)
			require.NoError(t, child.Process.Kill())
			e = child.Wait()
			waited = true
			var exit *exec.ExitError
			require.ErrorAs(t, e, &exit)
			require.Equal(t, syscall.SIGKILL, exit.Sys().(syscall.WaitStatus).Signal())
			a, e := Open(dir, "test-chain", 1<<20)
			require.NoError(t, e)
			defer a.Close()
			require.Zero(t, a.Next(), "no crash window may invent a send acknowledgment")
			if phase == "staged" {
				_, e = a.Read(0)
				require.ErrorIs(t, e, ErrMissing)
				require.ErrorIs(t, a.Pump(context.Background(), nil, func(context.Context, Record) error { t.Fatal("uncommitted block sent"); return nil }, 1), ErrMissing)
				return
			}
			var sent []int64
			require.NoError(t, a.Pump(context.Background(), nil, func(_ context.Context, r Record) error { sent = append(sent, r.Height); return nil }, 1))
			require.Equal(t, []int64{0}, sent)
			require.EqualValues(t, 1, a.Next())
			if phase == "acked" {
				require.FileExists(t, filepath.Join(dir, "broker-accepted"))
			}
			require.ErrorIs(t, a.Pump(context.Background(), nil, func(context.Context, Record) error { t.Fatal("acknowledged block replayed twice"); return nil }, 1), ErrMissing)
		})
	}
}
