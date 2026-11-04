package integration_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"

	"naxa.local/tssnetworkvalidation/internal/runner"
)

type recoveryReport struct {
	KilledPID, KilledExit, ReplayPID, ReplayExit int
	NewSession                                   runner.Report
}

// Fault orchestration lives only in test compilation, not production CLI flags.
func recoveryProbe(ctx context.Context, binary, parent string) (recoveryReport, error) {
	var report recoveryReport
	p, e := runner.NewPlan(ctx, binary, parent, 3)
	if e != nil {
		return report, e
	}
	processes, e := runner.StartPlan(ctx, binary, p)
	if e != nil {
		return report, e
	}
	defer runner.StopAll(processes)
	if e := runner.WaitReady(ctx, p, processes); e != nil {
		return report, e
	}
	report.KilledPID = processes[0].PID()
	if e := processes[0].Kill(); e != nil {
		return report, e
	}
	killed, e := processes[0].Wait(ctx)
	if e != nil {
		return report, e
	}
	report.KilledExit = killed.ExitCode
	if e := runner.StopAll(processes[1:]); e != nil {
		return report, e
	}
	replay, e := runner.StartWorker(ctx, binary, p, "A", p.Homes["A"])
	if e != nil {
		return report, e
	}
	defer runner.StopAll([]*runner.Process{replay})
	replayed, e := replay.Wait(ctx)
	if e != nil {
		return report, e
	}
	report.ReplayPID, report.ReplayExit = replayed.PID, replayed.ExitCode
	if replayed.ExitCode != 3 {
		return report, fmt.Errorf("old session replay returned %d", replayed.ExitCode)
	}
	if _, e := rand.Read(p.Manifest.SessionID[:]); e != nil {
		return report, e
	}
	p.Manifest.Attempt++
	if e := p.WriteManifest(); e != nil {
		return report, e
	}
	report.NewSession, e = runner.RunPlan(ctx, binary, p)
	return report, e
}
func cancellationProbe(ctx context.Context, binary, parent string) (runner.ProcessResult, error) {
	p, e := runner.NewPlan(ctx, binary, parent, 3)
	if e != nil {
		return runner.ProcessResult{}, e
	}
	process, e := runner.StartWorker(ctx, binary, p, "A", p.Homes["A"])
	if e != nil {
		return runner.ProcessResult{}, e
	}
	defer runner.StopAll([]*runner.Process{process})
	// Other peers are deliberately never started, so this interrupts real dial.
	timer := time.NewTimer(250 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return runner.ProcessResult{}, ctx.Err()
	case <-timer.C:
	}
	if e := process.Signal(); e != nil {
		return runner.ProcessResult{}, e
	}
	return process.Wait(ctx)
}
func wrongIdentityProbe(ctx context.Context, binary, parent string) (runner.ProcessResult, error) {
	p, e := runner.NewPlan(ctx, binary, parent, 3)
	if e != nil {
		return runner.ProcessResult{}, e
	}
	// Ask B's independently keyed home to authenticate as A, without reading keys.
	process, e := runner.StartWorker(ctx, binary, p, "A", p.Homes["B"])
	if e != nil {
		return runner.ProcessResult{}, e
	}
	defer runner.StopAll([]*runner.Process{process})
	return process.Wait(ctx)
}
