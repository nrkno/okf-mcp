package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/nrkno/plattform-okf-mcp/internal/checker"
	"github.com/nrkno/plattform-okf-mcp/internal/render"
)

// runRendering is a one-shot process operation. The controller remains
// interruptible while a worker captures, renders and publishes output. Returning
// on interruption may leave a worker blocked in I/O; main immediately exits with
// this status, terminating that worker. Do not reuse this boundary in a server.
func runRendering(opts checker.Options, presentation render.Options, timeout time.Duration, stdout, stderr io.Writer) int {
	// Go normally terminates on a broken stdout/stderr pipe before Write can
	// return EPIPE. Keep output failures on the documented exit-2 path instead.
	pipeSignal := make(chan os.Signal, 1)
	signal.Notify(pipeSignal, syscall.SIGPIPE)
	defer signal.Stop(pipeSignal)
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	completed := make(chan int, 1)
	go func() {
		completed <- renderToStreams(signalCtx, opts, presentation, timeout, stdout, stderr)
	}()
	select {
	case status := <-completed:
		if signalCtx.Err() != nil {
			return 2
		}
		return status
	case <-signalCtx.Done():
		// Even stderr may be an undrained pipe. Do not wait for an additional
		// diagnostic or for the publication worker before terminating the CLI.
		return 2
	}
}

// renderToStreams owns every potentially blocking output write. The timeout
// applies to capture and in-memory rendering; explicit interruption is observed
// by runRendering throughout publication to stdout and stderr as well.
func renderToStreams(parent context.Context, opts checker.Options, presentation render.Options, timeout time.Duration, stdout, stderr io.Writer) int {
	if parent.Err() != nil {
		return 2
	}
	if err := render.ValidateOptions(presentation); err != nil {
		_, _ = fmt.Fprintf(stderr, "okf-mcp: %v\n", err)
		return 2
	}
	if timeout <= 0 {
		_, _ = fmt.Fprintln(stderr, "okf-mcp: rendering timeout must be positive")
		return 2
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()

	type result struct {
		snapshot *checker.GraphSnapshot
		data     []byte
		err      error
	}
	completed := make(chan result, 1)
	go func() {
		snapshot, err := checker.CaptureGraph(ctx, opts)
		if err != nil {
			completed <- result{err: err}
			return
		}
		outputOpts := presentation
		outputOpts.Scope, outputOpts.ProfileLoaded = snapshot.Scope, snapshot.ProfileLoaded
		outputOpts.ProfilePath, outputOpts.InputSHA256 = snapshot.ProfilePath, snapshot.InputSHA256
		outputOpts.Unindexed, outputOpts.Reserved = snapshot.Unindexed, snapshot.Reserved
		outputOpts.ExcludedDirs = snapshot.ExcludedDirs
		outputOpts.IgnoreFile = snapshot.IgnoreFile
		outputOpts.IgnoredFiles, outputOpts.IgnoredDirs = snapshot.IgnoredFiles, snapshot.IgnoredDirs
		data, err := render.Render(ctx, snapshot.Graph, outputOpts)
		completed <- result{snapshot: snapshot, data: data, err: err}
	}()
	var out result
	select {
	case out = <-completed:
		if err := ctx.Err(); err != nil {
			out.err = err
		}
	case <-ctx.Done():
		out.err = ctx.Err()
	}
	if out.err != nil {
		// Quote diagnostics because paths and parser errors may contain terminal
		// control characters supplied by repository contents.
		_, _ = fmt.Fprintf(stderr, "okf-mcp: rendering failed: %q\n", out.err.Error())
		return 2
	}
	n, err := stdout.Write(out.data)
	if err == nil && n != len(out.data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "okf-mcp: write graph: %q\n", err.Error())
		return 2
	}
	snapshot := out.snapshot
	var diagnostics strings.Builder
	if !snapshot.ProfileLoaded {
		fmt.Fprintln(&diagnostics, "okf-mcp: no profile loaded; concept relationships are untyped")
	}
	if snapshot.IgnoreFile != "" {
		fmt.Fprintf(&diagnostics, "okf-mcp: ignore file %q\n", snapshot.IgnoreFile)
	}
	for _, path := range snapshot.IgnoredFiles {
		fmt.Fprintf(&diagnostics, "okf-mcp: ignored file %q\n", path)
	}
	for _, path := range snapshot.IgnoredDirs {
		fmt.Fprintf(&diagnostics, "okf-mcp: ignored directory %q\n", path)
	}
	for _, path := range snapshot.ExcludedDirs {
		fmt.Fprintf(&diagnostics, "okf-mcp: excluded directory %q\n", path)
	}
	for _, path := range snapshot.Unindexed {
		fmt.Fprintf(&diagnostics, "okf-mcp: excluded non-concept %q (no recognized frontmatter or non-empty type)\n", path)
	}
	edges := 0
	for _, group := range snapshot.Graph.OutEdges {
		edges += len(group)
	}
	fmt.Fprintf(&diagnostics, "okf-mcp: captured %d concepts, %d relationships and %d dangling references from %q (%d non-concept and %d reserved files excluded)\n",
		len(snapshot.Graph.Nodes), edges, len(snapshot.Graph.Dangling), snapshot.Scope, len(snapshot.Unindexed), len(snapshot.Reserved))
	if presentation.Format == "html" || (presentation.View != "" && presentation.View != "full") ||
		presentation.Focus != "" || len(presentation.Types) > 0 || len(presentation.Relationships) > 0 {
		fmt.Fprintln(&diagnostics, "okf-mcp: view selection and included/excluded counts are recorded in the artifact")
	}
	fmt.Fprintln(&diagnostics, "okf-mcp: export is not validation; use --validate for enforcement")
	if _, err := io.WriteString(stderr, diagnostics.String()); err != nil {
		return 2
	}
	return 0
}

// renderValues accepts both repeated flags and comma-separated canonical names.
// Empty components are errors, so a typo cannot silently broaden a selection.
type renderValues []string

func (v *renderValues) String() string { return strings.Join(*v, ",") }

func (v *renderValues) Set(raw string) error {
	values := strings.Split(raw, ",")
	for i, value := range values {
		values[i] = strings.TrimSpace(value)
		if values[i] == "" {
			return fmt.Errorf("expected non-empty comma-separated canonical names")
		}
	}
	*v = append(*v, values...)
	return nil
}
