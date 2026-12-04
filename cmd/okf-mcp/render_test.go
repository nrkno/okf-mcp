package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Decode the public export independently of the rendering implementation.
type renderCLIExport struct {
	SchemaVersion int    `json:"schema_version"`
	Scope         string `json:"scope"`
	ProfileLoaded bool   `json:"profile_loaded"`
	ProfilePath   string `json:"profile_path"`
	InputSHA256   string `json:"input_sha256"`
	Nodes         []struct {
		FilePath    string   `json:"file_path"`
		Type        string   `json:"type"`
		Title       string   `json:"title"`
		Description string   `json:"description"`
		Tags        []string `json:"tags"`
		Bundle      string   `json:"bundle"`
	} `json:"nodes"`
	Edges []struct {
		Source  string `json:"source"`
		Target  string `json:"target"`
		Type    string `json:"type"`
		Heading string `json:"heading"`
		Line    int    `json:"line"`
	} `json:"edges"`
	Dangling []struct {
		Source  string `json:"source"`
		Target  string `json:"target"`
		Heading string `json:"heading"`
		Line    int    `json:"line"`
	} `json:"dangling"`
	UnindexedFiles []string `json:"unindexed_files"`
	ReservedFiles  []string `json:"reserved_files"`
	ExcludedDirs   []string `json:"excluded_directories"`
	IgnoreFile     string   `json:"ignore_file"`
	IgnoredFiles   []string `json:"ignored_files"`
	IgnoredDirs    []string `json:"ignored_directories"`
}

func renderCLIRun(t *testing.T, bin, dir string, args ...string) (stdout, stderr string, exit int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("render command did not terminate: %v; stderr: %s", ctx.Err(), diagnostic.String())
	}
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("run render command: %v; stderr: %s", err, diagnostic.String())
	}
	return out.String(), diagnostic.String(), cmd.ProcessState.ExitCode()
}

func renderCLIRead(t *testing.T, data string) renderCLIExport {
	t.Helper()
	var result renderCLIExport
	decoder := json.NewDecoder(strings.NewReader(data))
	if err := decoder.Decode(&result); err != nil {
		t.Fatalf("decode graph export: %v\nstdout: %s", err, data)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		t.Fatalf("graph stdout contains trailing output: %v (%v)", err, extra)
	}
	if result.SchemaVersion != 1 {
		t.Errorf("schema_version = %d, want 1", result.SchemaVersion)
	}
	if result.Nodes == nil || result.Edges == nil || result.Dangling == nil || result.UnindexedFiles == nil || result.ReservedFiles == nil {
		t.Errorf("export collections must be arrays, including when empty: %s", data)
	}
	if digest, err := hex.DecodeString(result.InputSHA256); err != nil || len(digest) != 32 {
		t.Errorf("input_sha256 must identify the captured inputs, got %q", result.InputSHA256)
	}
	return result
}

func TestCLI_Render(t *testing.T) {
	bin := buildBinary(t)

	t.Run("help discovers rendering and its formats", func(t *testing.T) {
		out, diagnostic, exit := renderCLIRun(t, bin, t.TempDir(), "--help")
		if exit != 0 {
			t.Fatalf("--help exit=%d: %s", exit, diagnostic)
		}
		help := out + diagnostic
		for _, want := range []string{"-render", "-render-format", "mermaid, text, dot, json or html", "-render-view", "-render-type", "-render-relationship", "-render-focus", "-render-depth", "okf-mcp --render --path docs > graph.mmd", "--render-format json > graph.json", "--render-format html > graph.html"} {
			if !strings.Contains(help, want) {
				t.Errorf("help does not expose %q: %s", want, help)
			}
		}
	})

	t.Run("typed graph retains root paths and excludes ordinary navigation", func(t *testing.T) {
		dir := graphCLIFixture(t)
		if err := os.Rename(filepath.Join(dir, "docs/anchor.md"), filepath.Join(dir, "docs/source goal.md")); err != nil {
			t.Fatal(err)
		}
		graphCLIWrite(t, dir, "assets/config.yml", "example: true\n")
		graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement(
			"## Navigation\n\n[Guidance](/README.md)\n[Index](/docs/index.md)\n[Config](/assets/config.yml)\n\n"+
				"## Derived from\n\n[Source](/docs/source%20goal.md?view=source#details)\n"))
		out, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format", "json")
		if exit != 0 {
			t.Fatalf("render exit=%d: %s", exit, diagnostic)
		}
		got := renderCLIRead(t, out)
		if got.Scope != "." || !got.ProfileLoaded || got.ProfilePath != ".okf-profile.yaml" {
			t.Errorf("wrong scope/profile metadata: %+v", got)
		}
		if len(got.Nodes) != 2 || len(got.Edges) != 1 || len(got.Dangling) != 0 {
			t.Fatalf("graph must contain only two concepts and one authored edge: %+v", got)
		}
		edge := got.Edges[0]
		if edge.Source != "docs/retry.md" || edge.Target != "docs/source goal.md" || edge.Type != "derived-from" || edge.Heading != "Derived from" || edge.Line <= 0 {
			t.Errorf("resolved authored edge or provenance lost: %+v", edge)
		}
		for _, node := range got.Nodes {
			if node.Bundle != "docs" || node.Title == "" || node.Description == "" || len(node.Tags) != 2 {
				t.Errorf("concept metadata lost: %+v", node)
			}
		}
		if !reflect.DeepEqual(got.UnindexedFiles, []string{"README.md"}) || !reflect.DeepEqual(got.ReservedFiles, []string{"docs/index.md", "docs/log.md"}) {
			t.Errorf("excluded Markdown inventory is not explicit: %+v", got)
		}
		if !strings.Contains(diagnostic, "README.md") {
			t.Errorf("excluded non-concept should be disclosed on stderr: %s", diagnostic)
		}
		repeated, _, repeatedExit := renderCLIRun(t, bin, dir, "--render", "--render-format=json")
		if repeatedExit != 0 || repeated != out {
			t.Error("identical captured inputs must produce byte-identical exports")
		}
		selected, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=json", "--path", "docs")
		if exit != 0 {
			t.Fatalf("subtree render exit=%d: %s", exit, diagnostic)
		}
		subtree := renderCLIRead(t, selected)
		if subtree.Scope != "docs" || len(subtree.UnindexedFiles) != 0 || !reflect.DeepEqual(subtree.Edges, got.Edges) {
			t.Errorf("--path changed root-relative link resolution: %+v", subtree)
		}
	})

	t.Run("bundle metadata uses only selected ancestor indexes", func(t *testing.T) {
		dir := t.TempDir()
		graphCLIWrite(t, dir, "docs/index.md", "# Documentation\n")
		graphCLIWrite(t, dir, "docs/sub/note.md", frontmatter("note", "Note", "Nested note", nil))
		for _, tc := range []struct{ scope, bundle string }{{"docs", "docs"}, {"docs/sub", "docs/sub"}} {
			t.Run(tc.scope, func(t *testing.T) {
				out, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--path", tc.scope, "--render-format=json")
				if exit != 0 {
					t.Fatalf("scoped export failed: exit=%d: %s", exit, diagnostic)
				}
				got := renderCLIRead(t, out)
				if len(got.Nodes) != 1 || got.Nodes[0].FilePath != "docs/sub/note.md" || got.Nodes[0].Bundle != tc.bundle {
					t.Fatalf("incorrect scoped bundle metadata: %+v", got.Nodes)
				}
			})
		}
	})

	t.Run("selectable formats are clean stdout artifacts", func(t *testing.T) {
		dir := graphCLIFixture(t)
		for _, tc := range []struct{ format, prefix string }{
			{"mermaid", "flowchart TD\n"}, {"dot", "digraph okf {\n"}, {"text", "OKF document graph\n"},
		} {
			t.Run(tc.format, func(t *testing.T) {
				out, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--path=docs", "--render-format", tc.format)
				if exit != 0 || !strings.HasPrefix(out, tc.prefix) {
					t.Fatalf("exit=%d, stdout=%q, stderr=%s", exit, out, diagnostic)
				}
				if strings.Contains(out, "```") || strings.Contains(out, "okf-mcp: ") {
					t.Errorf("raw artifact contains Markdown fencing or CLI diagnostics: %s", out)
				}
				if tc.format == "mermaid" {
					defaultOut, _, defaultExit := renderCLIRun(t, bin, dir, "--render", "--path=docs")
					if defaultExit != 0 || defaultOut != out {
						t.Error("Mermaid must be the default render format")
					}
				}
			})
		}
	})

	t.Run("profile-free hidden selection and VCS exclusions", func(t *testing.T) {
		dir := t.TempDir()
		graphCLIWrite(t, dir, "a.md", frontmatter("guide", "A", "A guide", nil)+"## Related\n\n[B](/b.md)\n")
		graphCLIWrite(t, dir, "b.md", frontmatter("guide", "B", "Another guide", nil))
		graphCLIWrite(t, dir, ".notes/hidden.md", frontmatter("future-type", "Hidden", "Hidden concept", nil))
		graphCLIWrite(t, dir, ".git/ignored.md", "---\ntype: [\n---\n")
		for _, enabled := range []bool{false, true} {
			name, wantNodes := "default", 2
			args := []string{"--render", "--render-format=json"}
			if enabled {
				name, wantNodes = "enabled", 3
				args = append(args, "--enable-hidden")
			}
			t.Run(name, func(t *testing.T) {
				out, diagnostic, exit := renderCLIRun(t, bin, dir, args...)
				if exit != 0 {
					t.Fatalf("profile-free render exit=%d: %s", exit, diagnostic)
				}
				got := renderCLIRead(t, out)
				if got.ProfileLoaded || len(got.Nodes) != wantNodes || len(got.Edges) != 1 || got.Edges[0].Type != "untyped" {
					t.Errorf("wrong profile-free graph: %+v", got)
				}
				if !strings.Contains(strings.ToLower(diagnostic), "profile") || !strings.Contains(strings.ToLower(diagnostic), "untyped") {
					t.Errorf("profile-free relationship semantics must be disclosed: %s", diagnostic)
				}
			})
		}
	})

	t.Run("graph findings remain exportable while validation fails", func(t *testing.T) {
		dir := graphCLIFixture(t)
		graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement("## Derived from\n\n[Missing](./missing.md#source)\n"))
		out, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=json", "--path=docs")
		if exit != 0 {
			t.Fatalf("graph findings should remain inspectable: exit=%d: %s", exit, diagnostic)
		}
		got := renderCLIRead(t, out)
		if len(got.Nodes) != 2 || len(got.Edges) != 0 || len(got.Dangling) != 1 || got.Dangling[0].Target != "./missing.md#source" || got.Dangling[0].Source != "docs/retry.md" || got.Dangling[0].Heading != "Derived from" || got.Dangling[0].Line <= 0 {
			t.Fatalf("dangling provenance disappeared or became a fabricated concept/edge: %+v", got)
		}
		if !strings.Contains(diagnostic, "--validate") {
			t.Errorf("rendering must direct users to validation for enforcement: %s", diagnostic)
		}
		report, validateExit := graphCLIRun(t, bin, dir)
		if validateExit != 1 {
			t.Fatalf("validation must still reject the same graph: exit=%d, report=%+v", validateExit, report)
		}
		graphCLIRequireFinding(t, report, "dangling", "")
		graphCLIRequireFinding(t, report, "cardinality_violation", "requirement-has-source")
	})

	t.Run("undeclared concept types remain visible", func(t *testing.T) {
		dir := graphCLIFixture(t)
		graphCLIWrite(t, dir, "docs/anchor.md", frontmatter("future-type", "Future source", "A new concept type", nil))
		out, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=json", "--path=docs")
		if exit != 0 {
			t.Fatalf("export should not enforce type vocabulary: exit=%d: %s", exit, diagnostic)
		}
		got := renderCLIRead(t, out)
		if len(got.Nodes) != 2 || got.Nodes[0].Type != "future-type" || len(got.Edges) != 1 || got.Edges[0].Type != "derived-from" {
			t.Errorf("invalid endpoint must remain visible for diagnosis: %+v", got)
		}
		report, validateExit := graphCLIRun(t, bin, dir)
		if validateExit != 1 {
			t.Fatalf("validation must still reject unknown types: exit=%d", validateExit)
		}
		graphCLIRequireFinding(t, report, "W3", "")
		graphCLIRequireFinding(t, report, "profile_violations", "")
	})

	t.Run("empty corpus is a successful empty export", func(t *testing.T) {
		out, diagnostic, exit := renderCLIRun(t, bin, t.TempDir(), "--render", "--render-format=json")
		if exit != 0 {
			t.Fatalf("empty render exit=%d: %s", exit, diagnostic)
		}
		got := renderCLIRead(t, out)
		if len(got.Nodes)+len(got.Edges)+len(got.Dangling)+len(got.UnindexedFiles)+len(got.ReservedFiles) != 0 {
			t.Errorf("empty graph contains fabricated content: %+v", got)
		}
	})

	t.Run("untrusted filenames cannot inject terminal diagnostics", func(t *testing.T) {
		dir := t.TempDir()
		name := "unsafe\x1b[31m\nFORGED.md"
		graphCLIWrite(t, dir, name, "---\ntype: guide\n---\n")
		out, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=json")
		if exit != 0 {
			t.Fatalf("hostile filename should be represented safely: exit=%d: %q", exit, diagnostic)
		}
		got := renderCLIRead(t, out)
		if len(got.Nodes) != 1 || got.Nodes[0].FilePath != name {
			t.Errorf("escaped JSON must retain the original filename: %+v", got.Nodes)
		}
		if strings.Contains(diagnostic, "\x1b") || strings.Contains(diagnostic, "\nFORGED") || !strings.Contains(diagnostic, `unsafe\x1b[31m\nFORGED.md`) {
			t.Errorf("parser warnings must quote the hostile path: %q", diagnostic)
		}
	})

	t.Run("usage errors never publish artifacts or start MCP", func(t *testing.T) {
		dir := graphCLIFixture(t)
		for _, tc := range []struct {
			name string
			args []string
		}{
			{"unknown format", []string{"--render", "--render-format=svg"}},
			{"format without render", []string{"--render-format=mermaid"}},
			{"render format with validation", []string{"--validate", "--render-format=mermaid"}},
			{"validation report format", []string{"--render", "--format=json"}},
			{"all validation", []string{"--render", "--validate"}},
			{"document validation", []string{"--render", "--validate-docs"}},
			{"profile validation", []string{"--render", "--validate-profile"}},
			{"graph validation", []string{"--render", "--validate-graph"}},
			{"positional argument", []string{"--render", "docs"}},
			{"zero timeout", []string{"--render", "--timeout=0"}},
			{"negative timeout", []string{"--render", "--timeout=-1s"}},
			{"expired deadline", []string{"--render", "--timeout=1ns"}},
			{"outside root", []string{"--render", "--path=.."}},
			{"file as corpus", []string{"--render", "--path=docs/anchor.md"}},
			{"missing scope", []string{"--render", "--path=absent"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				out, diagnostic, exit := renderCLIRun(t, bin, dir, tc.args...)
				if exit != 2 || out != "" || diagnostic == "" {
					t.Errorf("incomplete export must exit 2 with stderr only: exit=%d stdout=%q stderr=%q", exit, out, diagnostic)
				}
			})
		}
	})

	t.Run("capture failures never publish partial graphs", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			setup func(*testing.T, string)
			args  []string
		}{
			{"malformed concept YAML", func(t *testing.T, dir string) { graphCLIWrite(t, dir, "docs/bad.md", "---\ntype: [\n---\n") }, nil},
			{"invalid discovered profile", func(t *testing.T, dir string) { graphCLIWrite(t, dir, ".okf-profile.yaml", "name: [\n") }, nil},
			{"duplicate profile definitions", func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, ".okf-profile.yaml", strings.Replace(graphCLIProfile, "  - name: anchor\n", "  - name: anchor\n  - name: anchor\n", 1))
			}, nil},
			{"required missing profile", func(t *testing.T, dir string) {
				if err := os.Remove(filepath.Join(dir, ".okf-profile.yaml")); err != nil {
					t.Fatal(err)
				}
			}, []string{"--require-profile"}},
			{"explicit missing profile", nil, []string{"--profile=missing.yaml"}},
			{"symbolic link", func(t *testing.T, dir string) {
				if err := os.Symlink("anchor.md", filepath.Join(dir, "docs/linked.md")); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			}, nil},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := graphCLIFixture(t)
				if tc.setup != nil {
					tc.setup(t, dir)
				}
				args := append([]string{"--render", "--render-format=json", "--path=docs"}, tc.args...)
				out, diagnostic, exit := renderCLIRun(t, bin, dir, args...)
				if exit != 2 || out != "" || diagnostic == "" {
					t.Errorf("capture failure must exit 2 with stderr only: exit=%d stdout=%q stderr=%q", exit, out, diagnostic)
				}
			})
		}
	})

	for _, stream := range []string{"stdout", "stderr"} {
		t.Run("open "+stream+" pipe honors interruption during publication", func(t *testing.T) {
			if runtime.GOOS == "windows" {
				t.Skip("os.Process.Signal(os.Interrupt) is unsupported on Windows")
			}
			dir := t.TempDir()
			// Eight MiB keeps either the graph artifact or the profile-error
			// diagnostic larger than the pipe's buffer. A single observed byte
			// proves publication has started without allowing it to finish.
			large := strings.Repeat("x", 8<<20)
			wantPrefix := byte('{')
			if stream == "stdout" {
				graphCLIWrite(t, dir, "large.md", frontmatter("note", large, "Large graph export", nil))
			} else {
				graphCLIWrite(t, dir, ".okf-profile.yaml", "version: "+large+"\n")
				wantPrefix = 'o' // "okf-mcp: rendering failed: ..."
			}
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := reader.Close(); err != nil {
					t.Errorf("close stalled output reader: %v", err)
				}
			})
			writerClosed := false
			t.Cleanup(func() {
				if !writerClosed {
					if err := writer.Close(); err != nil {
						t.Errorf("close stalled output writer: %v", err)
					}
				}
			})
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, "--render", "--render-format=json")
			cmd.Dir = dir
			var diagnostic bytes.Buffer
			cmd.Stdout, cmd.Stderr = writer, &diagnostic
			if stream == "stderr" {
				cmd.Stdout, cmd.Stderr = io.Discard, writer
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			finished := make(chan error, 1)
			go func() { finished <- cmd.Wait() }()
			waited := false
			t.Cleanup(func() {
				if !waited {
					cancel()       // Kill and reap a stuck child before closing the pipe.
					_ = <-finished // A killed child is expected to return a wait error.
				}
			})
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			writerClosed = true
			var prefix [1]byte
			if _, err := io.ReadFull(reader, prefix[:]); err != nil {
				t.Fatalf("export did not begin publication: %v", err)
			}
			if prefix[0] != wantPrefix {
				t.Fatalf("expected %s publication beginning with %q, got %q", stream, wantPrefix, prefix)
			}
			if err := cmd.Process.Signal(os.Interrupt); err != nil {
				t.Fatalf("interrupt publishing process: %v", err)
			}
			select {
			case err := <-finished:
				waited = true
				var exitErr *exec.ExitError
				if !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 {
					t.Fatalf("interrupted publication must exit 2: err=%v stderr=%s", err, diagnostic.String())
				}
			case <-time.After(5 * time.Second):
				t.Fatal("SIGINT did not terminate publication while the output pipe remained open and undrained")
			}
		})
	}

	t.Run("closed stdout pipe reports a write failure", func(t *testing.T) {
		reader, writer, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := writer.Close(); err != nil {
				t.Errorf("close output pipe: %v", err)
			}
		})
		// Close before starting the child so EPIPE does not depend on timing.
		if err := reader.Close(); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, "--render", "--render-format=json", "--path=docs")
		cmd.Dir = graphCLIFixture(t)
		var diagnostic bytes.Buffer
		cmd.Stdout, cmd.Stderr = writer, &diagnostic
		err = cmd.Run()
		var exitErr *exec.ExitError
		if ctx.Err() != nil || !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 || !strings.Contains(diagnostic.String(), "write graph") {
			t.Fatalf("closed pipe must be reported as exit 2, not SIGPIPE: err=%v ctx=%v stderr=%s", err, ctx.Err(), diagnostic.String())
		}
	})

	t.Run("stdout write failure is unsuccessful", func(t *testing.T) {
		full, err := os.OpenFile("/dev/full", os.O_WRONLY, 0)
		if err != nil {
			t.Skipf("write-failure device unavailable: %v", err)
		}
		t.Cleanup(func() {
			if err := full.Close(); err != nil {
				t.Errorf("close output-failure device: %v", err)
			}
		})
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, "--render", "--render-format=json", "--path=docs")
		cmd.Dir = graphCLIFixture(t)
		var diagnostic bytes.Buffer
		cmd.Stdout, cmd.Stderr = full, &diagnostic
		err = cmd.Run()
		var exitErr *exec.ExitError
		if ctx.Err() != nil || !errors.As(err, &exitErr) || exitErr.ExitCode() != 2 || diagnostic.Len() == 0 {
			t.Fatalf("output failure must be reported as exit 2: err=%v ctx=%v stderr=%s", err, ctx.Err(), diagnostic.String())
		}
	})
}
