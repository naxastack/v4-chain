package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	tss "github.com/dydxprotocol/v4-chain/protocol/tss"
	"github.com/dydxprotocol/v4-chain/protocol/tss/store"
	reg "naxa.local/tssnetworkvalidation/internal/bitcoinregtest"
)

type SoakOptions struct {
	StateParent string
	Duration    time.Duration
	MinSessions int
}
type SoakReport struct {
	Status, StateRoot    string
	FailurePhase         string
	Source               BuildSource
	Started, Finished    time.Time
	RequestedSeconds     int64
	Sessions, Cycles     int
	PeakSupervisorRSS    uint64
	Reports, SampleFiles []string
	WorkerSampleFiles    []string
	Limitations          []string
}

// RunSoakValidation is a bounded ordinary workflow, not a persistent worker.
// Repeated-process resource behavior is tested separately in package runtime.
func RunSoakValidation(ctx context.Context, binary string, o SoakOptions) (report SoakReport, retErr error) {
	if e := ctx.Err(); e != nil {
		return report, e
	}
	if o.Duration < 30*time.Minute || o.Duration > time.Hour || o.MinSessions < 100 || o.MinSessions > 100000 || o.StateParent == "" {
		return report, tss.ErrConfig
	}
	if e := validateBinary(binary); e != nil {
		return report, e
	}
	h, e := store.OpenHome(o.StateParent, false)
	if e != nil {
		return report, e
	}
	if e = h.Close(); e != nil {
		return report, e
	}
	root, e := os.MkdirTemp(o.StateParent, "tss-soak-")
	if e != nil {
		return report, tss.ErrIO
	}
	report = SoakReport{Status: "failed", StateRoot: root, Started: time.Now().UTC(), RequestedSeconds: int64(o.Duration / time.Second), Limitations: []string{"Loopback Linux validation, not production capacity or NAXA integration.", "Workflow workers restart each ceremony; persistent-worker leak coverage is separate.", "Old sufficient shares, side channels, full-home rollback and pre-release licensing remain deferred."}}
	report.Source, e = source(binary)
	if e != nil {
		return report, e
	}
	ctx, cancel := context.WithTimeout(ctx, o.Duration+15*time.Minute)
	defer cancel()
	ctx = context.WithValue(ctx, soakMonitorKey{}, root)
	initial, e := SampleOwnedProcess(os.Getpid(), "")
	if e != nil {
		return report, e
	}
	var mu sync.Mutex
	var samples []ProcessSample
	var sampleErr error
	var sampleFiles []string
	var peakRSS uint64
	var warmFD int
	done := make(chan struct{})
	samplerCtx, stopSampler := context.WithCancel(ctx)
	flush := func() error {
		if len(samples) == 0 {
			return nil
		}
		raw, e := json.Marshal(samples)
		if e != nil {
			return e
		}
		path := filepath.Join(root, fmt.Sprintf("samples-%04d.json", len(sampleFiles)))
		if e = store.WritePublicExclusive(path, raw); e != nil {
			return e
		}
		sampleFiles = append(sampleFiles, path)
		samples = nil
		return nil
	}
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-samplerCtx.Done():
				return
			case <-ticker.C:
			}
			s, e := SampleOwnedProcess(initial.PID, initial.StartTime)
			mu.Lock()
			if e == nil && s.RSSBytes > 256<<20 {
				e = tss.ErrResource
			}
			if e == nil && (s.FD > initial.FD+64 || s.Threads > 128) {
				e = tss.ErrResource
			}
			if e == nil {
				samples = append(samples, s)
				if s.RSSBytes > peakRSS {
					peakRSS = s.RSSBytes
				}
				if len(samples) == 60 {
					e = flush()
				}
			}
			if e != nil {
				sampleErr = e
				mu.Unlock()
				cancel()
				return
			}
			mu.Unlock()
		}
	}()
	defer func() {
		stopSampler()
		<-done
		mu.Lock()
		retErr = errors.Join(retErr, sampleErr, flush())
		mu.Unlock()
		report.SampleFiles = sampleFiles
		report.PeakSupervisorRSS = peakRSS
		report.WorkerSampleFiles, _ = filepath.Glob(filepath.Join(root, "worker-samples-*.json"))
		if retErr == nil && len(report.WorkerSampleFiles) == 0 {
			retErr = tss.ErrIO
		}
		report.Finished = time.Now().UTC()
		if retErr != nil {
			var diagnostic *processSampleFailure
			if errors.As(retErr, &diagnostic) {
				report.FailurePhase = diagnostic.phase
			} else if sampleErr != nil {
				report.FailurePhase = "supervisor/sample-or-report"
			}
		}
		if retErr == nil && ctx.Err() == nil && report.Sessions >= o.MinSessions && report.Finished.Sub(report.Started) >= o.Duration {
			report.Status = "completed"
		} else {
			report.Status = "failed"
			if retErr == nil {
				retErr = ctx.Err()
				if retErr == nil {
					retErr = tss.ErrProtocol
				}
			}
		}
	}()
	for time.Since(report.Started) < o.Duration || report.Sessions < o.MinSessions {
		if e = ctx.Err(); e != nil {
			return report, e
		}
		if report.Cycles >= 512 {
			return report, tss.ErrResource
		}
		report.FailurePhase = "workflow/budget"
		if _, e = reg.CheckBudget(root); e != nil {
			return report, e
		}
		scenario := []string{"refresh3", "threshold-grow-shrink"}[report.Cycles%2]
		report.FailurePhase = "workflow/" + scenario
		r, e := RunMaintenanceValidation(ctx, binary, root, scenario)
		if e != nil {
			return report, e
		}
		// Stream individual bounded reports rather than retaining the entire run.
		for stage, s := range r.Sessions {
			report.FailurePhase = "workflow/public-report"
			raw, e := json.Marshal(s)
			if e != nil {
				return report, e
			}
			path := filepath.Join(root, fmt.Sprintf("cycle-%03d-stage-%02d.json", report.Cycles, stage))
			if e = store.WritePublicExclusive(path, raw); e != nil {
				return report, e
			}
			report.Reports = append(report.Reports, path)
			report.Sessions += len(s.Signatures)
		}
		report.Cycles++
		report.FailurePhase = "supervisor/idle-check"
		mu.Lock()
		idle, idleErr := SampleOwnedProcess(initial.PID, initial.StartTime)
		mu.Unlock()
		if idleErr != nil {
			return report, idleErr
		}
		if warmFD == 0 {
			warmFD = idle.FD
		} else if idle.FD > warmFD {
			return report, tss.ErrResource
		}
	}
	report.FailurePhase = ""
	return report, nil
}
