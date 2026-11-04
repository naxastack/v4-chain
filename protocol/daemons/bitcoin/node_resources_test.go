package bitcoin_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Whole-node observations only. RSS/HWM cannot establish the admission heap
// target; the isolated coordinator pressure test measures that separately.
func recordNodeResources(t *testing.T, pid int, phase string) {
	t.Helper()
	if os.Getenv("NAXA_D13_NODE_RESOURCE") != "1" {
		return
	}
	dir := os.Getenv("NAXA_NODE_ARTIFACT_DIR")
	if !filepath.IsAbs(dir) {
		t.Fatal("absolute resource artifact directory required")
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	status, e := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if e != nil {
		t.Fatal(e)
	}
	fds, e := os.ReadDir(fmt.Sprintf("/proc/%d/fd", pid))
	if e != nil {
		t.Fatal(e)
	}
	sockets := 0
	for _, fd := range fds {
		target, e := os.Readlink(fmt.Sprintf("/proc/%d/fd/%s", pid, fd.Name()))
		if e == nil && strings.HasPrefix(target, "socket:[") {
			sockets++
		}
	}
	path := filepath.Join(dir, fmt.Sprintf("resource-%s-pid-%d.txt", phase, pid))
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		t.Fatal(e)
	}
	_, we := fmt.Fprintf(f, "phase=%s pid=%d fd=%d socket_fd=%d\n%s", phase, pid, len(fds), sockets, status)
	ce := f.Close()
	if we != nil || ce != nil {
		t.Fatal(we, ce)
	}
	var memory []string
	for _, line := range strings.Split(string(status), "\n") {
		if strings.HasPrefix(line, "VmRSS:") || strings.HasPrefix(line, "VmHWM:") || strings.HasPrefix(line, "Threads:") {
			memory = append(memory, line)
		}
	}
	t.Logf("whole-node resources phase=%s pid=%d fd=%d socket_fd=%d %s", phase, pid, len(fds), sockets, strings.Join(memory, "; "))
}
