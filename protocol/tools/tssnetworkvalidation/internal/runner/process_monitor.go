package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
)

type soakMonitorKey struct{}
type processMonitor struct {
	stop context.CancelFunc
	done chan struct{}
	err  error
}

type processSampleFailure struct {
	phase string
	err   error
}

func (e *processSampleFailure) Error() string { return "owned process sampling failed" }
func (e *processSampleFailure) Unwrap() error { return e.err }

func startProcessMonitor(process *os.Process, dir string) (*processMonitor, error) {
	pid := process.Pid
	var first ProcessSample
	var e error
	for attempt := 0; attempt < 100; attempt++ {
		first, e = SampleOwnedProcess(pid, "")
		if e == nil {
			break
		}
		if errors.Is(e, errOwnedProcessExited) {
			done := make(chan struct{})
			close(done)
			return &processMonitor{stop: func() {}, done: done}, nil
		}
		time.Sleep(time.Millisecond)
	}
	if e != nil {
		return nil, &processSampleFailure{phase: "worker/start-sample", err: e}
	}
	ctx, stop := context.WithCancel(context.Background())
	monitor := &processMonitor{stop: stop, done: make(chan struct{})}
	go func() {
		defer close(monitor.done)
		samples := []ProcessSample{first}
		defer func() {
			raw, e := json.Marshal(samples)
			if e == nil {
				e = store.WritePublicExclusive(filepath.Join(dir, fmt.Sprintf("worker-samples-%d-%s.json", pid, first.StartTime)), raw)
			}
			if monitor.err == nil && e != nil {
				monitor.err = &processSampleFailure{phase: "worker/sample-report", err: e}
			}
		}()
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			sample, e := SampleOwnedProcess(pid, first.StartTime)
			if e != nil {
				if errors.Is(e, errOwnedProcessExited) {
					return
				}
				if _, exit := os.Stat(fmt.Sprintf("/proc/%d", pid)); os.IsNotExist(exit) {
					return
				}
				monitor.err = &processSampleFailure{phase: "worker/sample-read", err: e}
				_ = process.Signal(os.Interrupt)
				return
			}
			samples = append(samples, sample)
			if sample.RSSBytes > 256<<20 || len(samples) > 256 {
				monitor.err = &processSampleFailure{phase: "worker/sample-budget", err: tss.ErrResource}
				_ = process.Signal(os.Interrupt)
				return
			}
		}
	}()
	return monitor, nil
}
