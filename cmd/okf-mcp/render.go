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
func runRendering(opts checker.Options, format string, timeout time.Duration, stdout, stderr io.Writer) int {
	// Go normally terminates on a broken stdout/stderr pipe before Write can
	// return EPIPE. Keep output failures on the documented exit-2 path instead.
	pipeSignal := make(chan os.Signal, 1)
	signal.Notify(pipeSignal, syscall.SIGPIPE)
	defer signal.Stop(pipeSignal)
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	completed := make(chan int, 1)
	go func() {
		completed <- renderToStreams(signalCtx, opts, format, timeout, stdout, stderr)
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
func renderToStreams(parent context.Context, opts checker.Options, format string, timeout time.Duration, stdout, stderr io.Writer) int {
	if parent.Err() != nil {
		return 2
	}
	if err := render.ValidateFormat(format); err != nil {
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
		data, err := render.Render(ctx, snapshot.Graph, render.Options{
			Format: format, Scope: snapshot.Scope, ProfileLoaded: snapshot.ProfileLoaded,
			ProfilePath: snapshot.ProfilePath, InputSHA256: snapshot.InputSHA256,
			Unindexed: snapshot.Unindexed, Reserved: snapshot.Reserved,
		})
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
	for _, path := range snapshot.Unindexed {
		fmt.Fprintf(&diagnostics, "okf-mcp: excluded non-concept %q (no recognized frontmatter or non-empty type)\n", path)
	}
	edges := 0
	for _, group := range snapshot.Graph.OutEdges {
		edges += len(group)
	}
	fmt.Fprintf(&diagnostics, "okf-mcp: exported %d concepts, %d relationships and %d dangling references from %q (%d non-concept and %d reserved files excluded); export is not validation, use --validate for enforcement\n",
		len(snapshot.Graph.Nodes), edges, len(snapshot.Graph.Dangling), snapshot.Scope, len(snapshot.Unindexed), len(snapshot.Reserved))
	if _, err := io.WriteString(stderr, diagnostics.String()); err != nil {
		return 2
	}
	return 0
}
