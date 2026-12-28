package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/nrkno/plattform-okf-mcp/internal/checker"
)

// runValidation is a process-boundary operation: cancellation ends the command,
// even if a filesystem read cannot return promptly. The worker only reads
// source files and holds in-memory snapshots; it creates no temporary files or
// child servers that could survive process exit.
func runValidation(opts checker.Options, format string, timeout time.Duration, stdout, stderr io.Writer) int {
	if format != "text" && format != "json" {
		_, _ = fmt.Fprintf(stderr, "okf-mcp: unsupported report format %q (want text or json)\n", format)
		return 2
	}
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return writeValidationReport(checkWithTimeout(signalCtx, opts, timeout), format, stdout, stderr)
}

// A timed-out filesystem operation may not return immediately. Bound active
// validation workers across all requests in this process, retaining admission
// until the actual worker returns rather than until its caller stops waiting.
const maxValidationWorkers = 2

type validationExecutor struct {
	permits chan struct{}
}

var validationWorkers = &validationExecutor{permits: make(chan struct{}, maxValidationWorkers)}

// checkWithTimeout is shared by the CLI and MCP. The deadline covers admission
// as well as execution.
func checkWithTimeout(parent context.Context, opts checker.Options, timeout time.Duration) checker.Report {
	return validationWorkers.run(parent, opts, timeout, checker.Run)
}

func (e *validationExecutor) run(parent context.Context, opts checker.Options, timeout time.Duration, check func(context.Context, checker.Options) checker.Report) checker.Report {
	if timeout <= 0 {
		return checker.Incomplete(opts, fmt.Errorf("validation timeout must be positive"))
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return checker.Incomplete(opts, err)
	}
	select {
	case e.permits <- struct{}{}:
	case <-ctx.Done():
		return checker.Incomplete(opts, ctx.Err())
	}
	if err := ctx.Err(); err != nil {
		<-e.permits
		return checker.Incomplete(opts, err)
	}
	completed := make(chan checker.Report, 1)
	go func() {
		defer func() { <-e.permits }()
		if err := ctx.Err(); err != nil {
			completed <- checker.Incomplete(opts, err)
			return
		}
		// Buffering lets a worker finish without an abandoned result receiver.
		completed <- check(ctx, opts)
	}()
	var report checker.Report
	select {
	case report = <-completed:
		if err := ctx.Err(); err != nil {
			report = checker.Incomplete(opts, err)
		}
	case <-ctx.Done():
		report = checker.Incomplete(opts, ctx.Err())
	}
	return report
}

func writeValidationReport(report checker.Report, format string, stdout, stderr io.Writer) int {
	if format == "json" {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			_, _ = fmt.Fprintf(stderr, "okf-mcp: write report: %v\n", err)
			return 2
		}
		return report.ExitCode()
	}
	var out strings.Builder
	fmt.Fprintf(&out, "okf-mcp: %s validation: %s (scope %s)\n", report.Mode, report.Status, report.Scope)
	if report.ProfileLoaded {
		fmt.Fprintf(&out, "Profile: %s\n", report.ProfilePath)
	} else {
		fmt.Fprintln(&out, "No profile loaded; see skipped checks for unavailable profile rules.")
	}
	if report.IgnoreFile != "" {
		fmt.Fprintf(&out, "Ignore file: %q\n", report.IgnoreFile)
	}
	for _, path := range report.IgnoredFiles {
		fmt.Fprintf(&out, "Ignored file: %q\n", path)
	}
	for _, path := range report.IgnoredDirectories {
		fmt.Fprintf(&out, "Ignored directory: %q\n", path)
	}
	for _, path := range report.ExcludedDirectories {
		fmt.Fprintf(&out, "Excluded directory: %q\n", path)
	}
	if len(report.ChecksNotCompleted) > 0 {
		fmt.Fprintf(&out, "Checks not completed: %s\n", strings.Join(report.ChecksNotCompleted, ", "))
	}
	for _, skipped := range report.ChecksSkipped {
		fmt.Fprintf(&out, "Skipped check %s: %s\n", skipped.Check, skipped.Reason)
	}
	for _, f := range report.Findings {
		policy := "advisory"
		if f.Blocking {
			policy = "blocking"
		}
		fmt.Fprint(&out, f.File)
		if f.FileLine > 0 {
			fmt.Fprintf(&out, " (file line %d)", f.FileLine)
		}
		if f.RelationshipKey != "" {
			fmt.Fprintf(&out, " (relationships.%s)", f.RelationshipKey)
		}
		if f.BodyLine > 0 {
			fmt.Fprintf(&out, " (body line %d)", f.BodyLine)
		}
		fmt.Fprintf(&out, ": [%s] %s (%s): %s", f.Code, f.Severity, policy, f.Message)
		if f.Target != "" {
			fmt.Fprintf(&out, " (target %q, heading %q)", f.Target, f.Heading)
		}
		fmt.Fprintln(&out)
	}
	for _, rule := range report.InvariantMatches {
		fmt.Fprintf(&out, "Invariant %s: %d matching concepts (%s)\n", rule.ID, rule.Matched, rule.SourceType)
	}
	fmt.Fprintf(&out, "%d files (%d concepts, %d reserved): %d blocking findings; %d errors, %d warnings, %d notifications\n",
		report.Summary.Files, report.Summary.Documents, report.Summary.Reserved, report.Summary.Blocking,
		report.Summary.Errors, report.Summary.Warnings, report.Summary.Notifications)
	fmt.Fprintf(&out, "Completed checks: %s\n", strings.Join(report.ChecksCompleted, ", "))
	if _, err := io.WriteString(stderr, out.String()); err != nil {
		return 2
	}
	return report.ExitCode()
}
