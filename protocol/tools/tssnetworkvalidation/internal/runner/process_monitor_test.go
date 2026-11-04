package runner

import (
	"encoding/json"
	"errors"
	"fmt"
	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestMonitorJoinsAndWritesPublicSamples(t *testing.T) {
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command("/bin/sleep", "0.2")
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer cmd.Process.Kill()
	monitor, e := startProcessMonitor(cmd.Process, dir)
	if e != nil {
		cmd.Wait()
		t.Fatal(e)
	}
	if e = cmd.Wait(); e != nil {
		t.Fatal(e)
	}
	monitor.stop()
	<-monitor.done
	if monitor.err != nil {
		t.Fatal(monitor.err)
	}
	files, e := filepath.Glob(filepath.Join(dir, "worker-samples-*.json"))
	if e != nil || len(files) != 1 {
		t.Fatal(files, e)
	}
	raw, e := os.ReadFile(files[0])
	if e != nil {
		t.Fatal(e)
	}
	var samples []ProcessSample
	if json.Unmarshal(raw, &samples) != nil || len(samples) == 0 || samples[0].PID != cmd.Process.Pid {
		t.Fatal("missing public samples")
	}
}

func TestSamplerExitDuringFDRead(t *testing.T) {
	cmd := exec.Command("/bin/true")
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer cmd.Wait()
	statPath := fmt.Sprintf("/proc/%d/stat", cmd.Process.Pid)
	deadline := time.Now().Add(time.Second)
	var raw []byte
	for time.Now().Before(deadline) {
		var e error
		raw, e = os.ReadFile(statPath)
		if e != nil {
			t.Fatal(e)
		}
		if strings.Contains(string(raw), ") Z ") {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !strings.Contains(string(raw), ") Z ") {
		t.Fatal("exit not observed")
	}
	// Model a live stat followed by an FD-read error as the real child exits.
	live := strings.Replace(string(raw), ") Z ", ") S ", 1)
	readFile := func(path string) ([]byte, error) {
		if strings.HasSuffix(path, "/stat") {
			return []byte(live), nil
		}
		return []byte("VmRSS:\t1024 kB\nThreads:\t1\n"), nil
	}
	readDir := func(string) ([]os.DirEntry, error) { return nil, syscall.EIO }
	_, e := sampleOwnedProcess(cmd.Process.Pid, "", readFile, readDir)
	if !errors.Is(e, errOwnedProcessExited) {
		t.Fatal("mid-read exit misclassified", e)
	}
}

func TestSamplerDoesNotHideLiveReadFailure(t *testing.T) {
	fail := func(string) ([]os.DirEntry, error) { return nil, syscall.EIO }
	_, e := sampleOwnedProcess(os.Getpid(), "", os.ReadFile, fail)
	if !errors.Is(e, tss.ErrIO) || errors.Is(e, errOwnedProcessExited) {
		t.Fatal("live I/O failure hidden", e)
	}
}

func TestSamplingFailureRedactsCause(t *testing.T) {
	cause := errors.Join(tss.ErrIO, errors.New("private-test-content"))
	e := &processSampleFailure{phase: "worker/sample-read", err: cause}
	if !errors.Is(e, tss.ErrIO) || strings.Contains(e.Error(), "private-test-content") {
		t.Fatal("invalid diagnostic wrapping")
	}
}

func TestMonitorTreatsUnreapedExitAsNormal(t *testing.T) {
	dir := t.TempDir()
	if e := os.Chmod(dir, 0700); e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command("/bin/true")
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer cmd.Wait()
	// Deliberately leave the owned child unreaped, reproducing the normal
	// /proc window between process exit and Cmd.Wait's final cleanup.
	deadline := time.Now().Add(time.Second)
	var monitor *processMonitor
	var err error
	for time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		raw, e := os.ReadFile(fmt.Sprintf("/proc/%d/stat", cmd.Process.Pid))
		if e != nil {
			t.Fatal(e)
		}
		if !strings.Contains(string(raw), ") Z ") {
			continue
		}
		monitor, err = startProcessMonitor(cmd.Process, dir)
		if err != nil {
			t.Fatalf("normal unreaped exit classified as sampling failure: %v", err)
		}
		monitor.stop()
		<-monitor.done
		if monitor.err != nil {
			t.Fatal(monitor.err)
		}
		return
	}
	t.Fatal("exit window not observed")
}
