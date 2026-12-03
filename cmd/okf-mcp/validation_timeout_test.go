package main

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nrkno/plattform-okf-mcp/internal/checker"
	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

func requireValidationIncomplete(t *testing.T, report checker.Report, reason string) {
	t.Helper()
	if report.Status != "incomplete" || report.Complete || report.ExitCode() != 2 {
		t.Fatalf("want incomplete validation with exit code 2, got %+v", report)
	}
	for _, finding := range report.Findings {
		if finding.Code == "INCOMPLETE" && strings.Contains(finding.Message, reason) {
			return
		}
	}
	t.Fatalf("missing incomplete reason %q: %+v", reason, report.Findings)
}

func TestValidationExecutorRetainsTimedOutWorkers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		executor := &validationExecutor{permits: make(chan struct{}, maxValidationWorkers)}
		release := make(chan struct{})
		var releaseOnce sync.Once
		defer releaseOnce.Do(func() { close(release) })
		started := make(chan struct{}, maxValidationWorkers)
		completed := make(chan checker.Report, maxValidationWorkers)
		var active, calls atomic.Int32
		// These controlled jobs deliberately ignore context cancellation, as a
		// synchronous filesystem read may do. A caller timing out must not free
		// capacity while its job is still inside the checker.
		blocked := func(context.Context, checker.Options) checker.Report {
			calls.Add(1)
			active.Add(1)
			defer active.Add(-1)
			started <- struct{}{}
			<-release
			return checker.Report{Status: "passed", Complete: true}
		}
		for range maxValidationWorkers {
			go func() {
				completed <- executor.run(context.Background(), checker.Options{}, time.Second, blocked)
			}()
		}
		for range maxValidationWorkers {
			<-started
		}
		for range maxValidationWorkers {
			requireValidationIncomplete(t, <-completed, "context deadline exceeded")
		}
		if got := active.Load(); got != maxValidationWorkers {
			t.Fatalf("active workers after their callers time out = %d, want %d", got, maxValidationWorkers)
		}

		for range 5 {
			report := executor.run(context.Background(), checker.Options{}, time.Second,
				func(context.Context, checker.Options) checker.Report {
					calls.Add(1)
					return checker.Report{Status: "passed", Complete: true}
				})
			requireValidationIncomplete(t, report, "context deadline exceeded")
		}
		if got := calls.Load(); got != maxValidationWorkers {
			t.Fatalf("started %d jobs while the worker limit is occupied, want %d", got, maxValidationWorkers)
		}

		releaseOnce.Do(func() { close(release) })
		synctest.Wait()
		if got := active.Load(); got != 0 {
			t.Fatalf("workers did not finish after release: %d still active", got)
		}
		report := executor.run(context.Background(), checker.Options{}, time.Second,
			func(context.Context, checker.Options) checker.Report {
				calls.Add(1)
				return checker.Report{Status: "passed", Complete: true}
			})
		if report.ExitCode() != 0 || calls.Load() != maxValidationWorkers+1 {
			t.Fatalf("admission did not recover after workers returned: calls=%d report=%+v", calls.Load(), report)
		}
	})
}

func TestValidationExecutorCancelsQueuedRequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		executor := &validationExecutor{permits: make(chan struct{}, 1)}
		release := make(chan struct{})
		defer close(release)
		started := make(chan struct{})
		occupied := make(chan checker.Report, 1)
		workerCtx, cancelWorker := context.WithCancel(context.Background())
		defer cancelWorker()
		go func() {
			occupied <- executor.run(workerCtx, checker.Options{}, time.Hour,
				func(context.Context, checker.Options) checker.Report {
					close(started)
					<-release
					return checker.Report{Status: "passed", Complete: true}
				})
		}()
		<-started

		queuedCtx, cancelQueued := context.WithCancel(context.Background())
		defer cancelQueued()
		queued := make(chan checker.Report, 1)
		var queuedStarted atomic.Bool
		go func() {
			queued <- executor.run(queuedCtx, checker.Options{}, time.Hour,
				func(context.Context, checker.Options) checker.Report {
					queuedStarted.Store(true)
					return checker.Report{Status: "passed", Complete: true}
				})
		}()
		synctest.Wait()
		cancelQueued()
		requireValidationIncomplete(t, <-queued, "context canceled")
		if queuedStarted.Load() {
			t.Fatal("canceled queued request started a worker")
		}
		cancelWorker()
		requireValidationIncomplete(t, <-occupied, "context canceled")
	})
}

func TestValidationExecutorDeadlineIncludesAdmission(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		executor := &validationExecutor{permits: make(chan struct{}, 1)}
		release := make(chan struct{})
		var releaseOnce sync.Once
		defer releaseOnce.Do(func() { close(release) })
		started := make(chan struct{})
		occupied := make(chan checker.Report, 1)
		go func() {
			occupied <- executor.run(context.Background(), checker.Options{}, time.Hour,
				func(context.Context, checker.Options) checker.Report {
					close(started)
					<-release
					return checker.Report{Status: "passed", Complete: true}
				})
		}()
		<-started
		time.AfterFunc(750*time.Millisecond, func() { releaseOnce.Do(func() { close(release) }) })
		finished := make(chan struct{})
		report := executor.run(context.Background(), checker.Options{}, time.Second,
			func(context.Context, checker.Options) checker.Report {
				defer close(finished)
				// This succeeds within a fresh one-second budget, but exceeds
				// the remaining 250 ms after admission to the existing budget.
				time.Sleep(500 * time.Millisecond)
				return checker.Report{Status: "passed", Complete: true}
			})
		requireValidationIncomplete(t, report, "context deadline exceeded")
		<-finished
		if report := <-occupied; report.ExitCode() != 0 {
			t.Fatalf("occupying job did not finish cleanly: %+v", report)
		}
	})
}

func TestValidationExecutorRejectsInvalidOrCanceledRequests(t *testing.T) {
	for _, tc := range []struct {
		name    string
		timeout time.Duration
		cancel  bool
		reason  string
	}{
		{name: "zero timeout", reason: "timeout must be positive"},
		{name: "negative timeout", timeout: -time.Second, reason: "timeout must be positive"},
		{name: "already canceled", timeout: time.Second, cancel: true, reason: "context canceled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				executor := &validationExecutor{permits: make(chan struct{}, 1)}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				if tc.cancel {
					cancel()
				}
				var called atomic.Bool
				report := executor.run(ctx, checker.Options{}, tc.timeout,
					func(context.Context, checker.Options) checker.Report {
						called.Store(true)
						return checker.Report{Status: "passed", Complete: true}
					})
				requireValidationIncomplete(t, report, tc.reason)
				synctest.Wait()
				if called.Load() {
					t.Fatal("invalid or canceled request started a worker")
				}
			})
		})
	}
}

func TestMCPValidationAdmissionTimeoutAndRecovery(t *testing.T) {
	// This test changes the same process-wide executor used by the real MCP
	// handler. It must not run in parallel with other MCP tests.
	previous := validationWorkers
	executor := &validationExecutor{permits: make(chan struct{}, maxValidationWorkers)}
	validationWorkers = executor
	t.Cleanup(func() { validationWorkers = previous })
	ctx, cancel := context.WithCancel(context.Background())
	release := make(chan struct{})
	var releaseOnce sync.Once
	started := make(chan struct{}, maxValidationWorkers)
	exited := make(chan struct{}, maxValidationWorkers)
	completed := make(chan checker.Report, maxValidationWorkers)
	for range maxValidationWorkers {
		go func() {
			completed <- executor.run(ctx, checker.Options{}, time.Hour,
				func(context.Context, checker.Options) checker.Report {
					defer func() { exited <- struct{}{} }()
					started <- struct{}{}
					<-release
					return checker.Report{Status: "passed", Complete: true}
				})
		}()
	}
	for range maxValidationWorkers {
		<-started
	}
	t.Cleanup(func() {
		cancel()
		releaseOnce.Do(func() { close(release) })
		for range maxValidationWorkers {
			<-exited
		}
	})
	cancel()
	for range maxValidationWorkers {
		requireValidationIncomplete(t, <-completed, "context canceled")
	}

	dir := graphCLIFixture(t)
	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()
	report := mcpValidate(t, srv, map[string]any{"type": "doc", "path": "docs", "timeout": "20ms"}, "incomplete")
	graphCLIRequireFinding(t, report.graphCLIReport, "INCOMPLETE", "context deadline exceeded")
	if report.Complete || report.Summary.Files != 0 {
		t.Fatalf("queued request must not report checks as run: %+v", report)
	}

	releaseOnce.Do(func() { close(release) })
	report = mcpValidate(t, srv, map[string]any{"path": "docs"}, "passed")
	if report.Type != "all" || report.Summary.Documents != 2 || report.Summary.Reserved != 2 || !report.ProfileLoaded {
		t.Fatalf("real validation did not recover after admission became available: %+v", report)
	}
}
