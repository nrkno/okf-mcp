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
	if timeout <= 0 {
		return writeValidationReport(checker.Incomplete(opts, fmt.Errorf("validation timeout must be positive")), format, stdout, stderr)
	}
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(signalCtx, timeout)
	defer cancel()
	completed := make(chan checker.Report, 1)
	go func() { completed <- checker.Run(ctx, opts) }()
	var report checker.Report
	select {
	case report = <-completed:
		if err := ctx.Err(); err != nil {
			report = checker.Incomplete(opts, err)
		}
	case <-ctx.Done():
		report = checker.Incomplete(opts, ctx.Err())
	}
	return writeValidationReport(report, format, stdout, stderr)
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
	} else if report.Mode == checker.Documents {
		fmt.Fprintln(&out, "No profile loaded; document type vocabulary was not checked.")
	}
	for _, f := range report.Findings {
		policy := "advisory"
		if f.Blocking {
			policy = "blocking"
		}
		fmt.Fprintf(&out, "%s: [%s] %s (%s): %s", f.File, f.Code, f.Severity, policy, f.Message)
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
