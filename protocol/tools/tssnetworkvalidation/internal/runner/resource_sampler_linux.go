package runner

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
)

var errOwnedProcessExited = errors.New("owned process exited")

// ProcessSample contains public process counters, never command arguments.
type ProcessSample struct {
	At          time.Time
	PID         int
	StartTime   string
	RSSBytes    uint64
	FD, Threads int
}

// An empty expectedStart is allowed only when capturing the initial identity.
func SampleOwnedProcess(pid int, expectedStart string) (ProcessSample, error) {
	return sampleOwnedProcess(pid, expectedStart, os.ReadFile, os.ReadDir)
}

func ownedProcessHasExited(pid int, expectedStart string) bool {
	raw, e := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if os.IsNotExist(e) {
		return true
	}
	if e != nil {
		return false
	}
	end := strings.LastIndexByte(string(raw), ')')
	if end < 0 {
		return false
	}
	fields := strings.Fields(string(raw)[end+1:])
	if len(fields) < 20 {
		return false
	}
	if expectedStart != "" && fields[19] != expectedStart {
		return false
	}
	return fields[0] == "Z" || fields[0] == "X"
}

func sampleOwnedProcess(pid int, expectedStart string, readFile func(string) ([]byte, error), readDir func(string) ([]os.DirEntry, error)) (s ProcessSample, retErr error) {
	// Recheck lifecycle on every failed read, not only on successful stat reads.
	// PID identity conflicts are never converted into a normal exit.
	observedStart := expectedStart
	defer func() {
		if pid <= 0 || !errors.Is(retErr, tss.ErrIO) {
			return
		}
		// Linux can remove fd/status data before publishing the final zombie state.
		// Bound this lifecycle-only retry; a live I/O failure remains a failure.
		for attempt := 0; attempt < 25; attempt++ {
			if ownedProcessHasExited(pid, observedStart) {
				retErr = errOwnedProcessExited
				return
			}
			if attempt < 24 {
				time.Sleep(4 * time.Millisecond)
			}
		}
	}()
	if pid <= 0 {
		return s, tss.ErrConfig
	}
	base := fmt.Sprintf("/proc/%d", pid)
	raw, e := readFile(base + "/stat")
	if e != nil {
		return s, tss.ErrIO
	}
	end := strings.LastIndexByte(string(raw), ')')
	if end < 0 {
		return s, tss.ErrIO
	}
	fields := strings.Fields(string(raw)[end+1:])
	if len(fields) < 20 {
		return s, tss.ErrIO
	}
	start := fields[19]
	if expectedStart != "" && start != expectedStart {
		return s, tss.ErrConflict
	}
	observedStart = start
	if fields[0] == "Z" || fields[0] == "X" {
		return s, errOwnedProcessExited
	}
	raw, e = readFile(base + "/status")
	if e != nil {
		return s, tss.ErrIO
	}
	s = ProcessSample{At: time.Now().UTC(), PID: pid, StartTime: start}
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "VmRSS:":
			n, err := strconv.ParseUint(f[1], 10, 64)
			if err != nil {
				return s, tss.ErrIO
			}
			s.RSSBytes = n * 1024
		case "Threads:":
			n, err := strconv.Atoi(f[1])
			if err != nil {
				return s, tss.ErrIO
			}
			s.Threads = n
		}
	}
	entries, e := readDir(base + "/fd")
	if e != nil {
		return s, tss.ErrIO
	}
	s.FD = len(entries)
	// Reject an exit/reuse race spanning the reads above.
	raw, e = readFile(base + "/stat")
	if e != nil {
		return s, tss.ErrIO
	}
	end = strings.LastIndexByte(string(raw), ')')
	if end < 0 {
		return s, tss.ErrIO
	}
	fields = strings.Fields(string(raw)[end+1:])
	if len(fields) < 20 || fields[19] != start {
		return s, tss.ErrConflict
	}
	if fields[0] == "Z" || fields[0] == "X" {
		return s, errOwnedProcessExited
	}
	if s.RSSBytes == 0 || s.Threads == 0 {
		return s, tss.ErrIO
	}
	return s, nil
}
