package main

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

func TestIgnorePolicyCLIAndMCP(t *testing.T) {
	bin := buildBinary(t)
	dir := graphCLIFixture(t)
	graphCLIWrite(t, dir, "AGENTS.md", "# Repository instructions\n")
	graphCLIWrite(t, dir, "tests/matrix.md", "# Traceability fixture\n")
	graphCLIWrite(t, dir, "generated/anchor.md", frontmatter("anchor", "Generated concept", "Excluded output", []string{"generated"}))
	graphCLIWrite(t, dir, "docs/README.md", frontmatter("anchor", "Nested readme", "An intentional concept", []string{"reference"}))
	graphCLIWrite(t, dir, "docs/old.draft.md", "# Scratch\n")
	graphCLIWrite(t, dir, "docs/.okfignore", "!not a root policy\n")
	good := "## Reading\n\n[Readme](/README.md)\n\n## Derived from\n\n[Source](/docs/anchor.md)\n"
	graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement(good))

	before, exit := graphCLIRun(t, bin, dir, "--path=.", "--require-profile")
	if exit != 1 || before.Complete || slices.Contains(before.ChecksCompleted, "dangling") {
		t.Fatalf("unclassified Markdown must still block validation: exit=%d report=%+v", exit, before)
	}
	graphCLIRequireFinding(t, before, "E1", "missing YAML frontmatter")

	policy := "/README.md\n/AGENTS.md\n/tests/matrix.md\n/generated/\n**/*.draft.md\n"
	graphCLIWrite(t, dir, ".okfignore", policy)
	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()

	wantFiles := []string{"AGENTS.md", "README.md", "docs/old.draft.md", "tests/matrix.md"}
	wantDirs := []string{"generated"}
	report, exit := graphCLIRun(t, bin, dir, "--path=.", "--require-profile")
	if exit != 0 || !report.Complete || report.Summary.Files != 5 ||
		report.IgnoreFile != ".okfignore" || !slices.Equal(report.IgnoredFiles, wantFiles) ||
		!slices.Equal(report.IgnoredDirectories, wantDirs) ||
		!slices.Contains(report.ChecksCompleted, "ignore_policy") {
		t.Fatalf("mixed repository must validate selected docs: exit=%d report=%+v", exit, report)
	}
	wire := mcpValidate(t, srv, map[string]any{"require_profile": true}, "passed")
	if !reflect.DeepEqual(report, wire.graphCLIReport) {
		t.Fatalf("CLI/MCP reports differ: %+v / %+v", report, wire.graphCLIReport)
	}
	list := callTool(t, srv, "list_docs", map[string]any{})
	listText := getTextContent(t, list)
	if list.IsError || strings.Contains(listText, "Generated concept") ||
		!strings.Contains(listText, "Nested readme") {
		t.Fatalf("MCP index did not use the root ignore policy: %s", listText)
	}

	out, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=json", "--require-profile")
	if exit != 0 {
		t.Fatalf("graph export failed: %s", diagnostic)
	}
	export := renderCLIRead(t, out)
	if len(export.Nodes) != 3 || len(export.Edges) != 1 || len(export.Dangling) != 0 ||
		export.IgnoreFile != report.IgnoreFile || !slices.Equal(export.IgnoredFiles, wantFiles) ||
		!slices.Equal(export.IgnoredDirs, wantDirs) || export.InputSHA256 != report.InputSHA256 {
		t.Fatalf("render and validation disagree: %+v / %+v", export, report)
	}
	html, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=html", "--require-profile")
	if exit != 0 || !strings.Contains(html, "ignored_files") || !strings.Contains(html, "tests/matrix.md") {
		t.Fatalf("HTML lacks capture metadata: exit=%d stderr=%s", exit, diagnostic)
	}

	// A scoped command still uses root-relative patterns, not a nested policy.
	scoped, exit := graphCLIRun(t, bin, dir, "--path=docs", "--require-profile")
	if exit != 0 || scoped.Summary.Files != 5 || !slices.Equal(scoped.IgnoredFiles, []string{"docs/old.draft.md"}) {
		t.Fatalf("scoped policy was rebased or replaced: %+v", scoped)
	}

	// A policy edit changes the fingerprint even with identical selected docs.
	graphCLIWrite(t, dir, ".okfignore", policy+"# review note\n")
	edited, exit := graphCLIRun(t, bin, dir, "--path=.", "--require-profile")
	if exit != 0 || edited.InputSHA256 == report.InputSHA256 {
		t.Fatalf("policy bytes were not fingerprinted: %+v", edited)
	}
	mcpValidate(t, srv, map[string]any{"require_profile": true}, "passed")

	// Ignoring a real concept cannot turn an asserted relationship into navigation.
	graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement(good+"\n[Generated](/generated/anchor.md)\n"))
	broken, exit := graphCLIRun(t, bin, dir, "--path=.", "--require-profile")
	if exit != 1 || !broken.Complete {
		t.Fatalf("ignored semantic target must be a completed graph violation: %+v", broken)
	}
	graphCLIRequireFinding(t, broken, "dangling", "")
	mcpValidate(t, srv, map[string]any{"require_profile": true}, "violations")
	out, diagnostic, exit = renderCLIRun(t, bin, dir, "--render", "--render-format=json", "--require-profile")
	if exit != 0 {
		t.Fatalf("broken graph must remain exportable: %s", diagnostic)
	}
	export = renderCLIRead(t, out)
	if len(export.Dangling) != 1 || export.Dangling[0].Target != "/generated/anchor.md" {
		t.Fatalf("ignored semantic target disappeared: %+v", export.Dangling)
	}
	graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement(good))

	// Direct scope/file selection must not bypass the repository policy.
	blocked, exit := graphCLIRun(t, bin, dir, "--path=generated", "--require-profile")
	if exit != 2 || blocked.Complete {
		t.Fatalf("direct ignored subtree was accepted: %+v", blocked)
	}
	graphCLIRequireFinding(t, blocked, "INCOMPLETE", "ignored by .okfignore")
	mcpValidate(t, srv, map[string]any{"type": "doc", "file_path": "README.md"}, "incomplete")
	_, diagnostic, exit = renderCLIRun(t, bin, dir, "--render", "--path=generated")
	if exit != 2 || !strings.Contains(diagnostic, "ignored by .okfignore") {
		t.Fatalf("renderer bypassed ignore selection: %s", diagnostic)
	}

	graphCLIWrite(t, dir, "docs/retry.md", "# Frontmatter accidentally removed\n")
	broken, exit = graphCLIRun(t, bin, dir, "--path=.", "--require-profile")
	if exit != 1 || broken.Complete {
		t.Fatalf("unignored malformed concept was hidden: %+v", broken)
	}
	graphCLIRequireFinding(t, broken, "E1", "missing YAML frontmatter")
	graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement(good))

	// Bad policy is an incomplete operation, not a permissive fallback.
	graphCLIWrite(t, dir, ".okfignore", "!keep.md\n")
	broken, exit = graphCLIRun(t, bin, dir, "--path=.", "--require-profile")
	if exit != 2 || broken.Complete || !slices.Contains(broken.ChecksNotCompleted, "ignore_policy") {
		t.Fatalf("malformed ignore policy accepted: %+v", broken)
	}
	mcpValidate(t, srv, map[string]any{"require_profile": true}, "incomplete")
	list = callTool(t, srv, "list_docs", map[string]any{})
	if !list.IsError {
		t.Fatal("MCP navigation used a permissive fallback")
	}
	out, diagnostic, exit = renderCLIRun(t, bin, dir, "--render")
	if exit != 2 || out != "" || !strings.Contains(diagnostic, ".okfignore:1") {
		t.Fatalf("malformed policy did not block export: %s", diagnostic)
	}
	// The focused profile-only mode deliberately does not scan the corpus.
	_, exit = graphCLIRunMode(t, bin, dir, "--validate-profile")
	if exit != 0 {
		t.Fatal("profile-only validation unexpectedly read corpus policy")
	}
}

func TestIgnorePolicyWithoutProfile(t *testing.T) {
	bin := buildBinary(t)
	dir := t.TempDir()
	graphCLIWrite(t, dir, "README.md", "# Repository guidance\n")
	graphCLIWrite(t, dir, "docs/guide.md", frontmatter("guide", "Guide", "Published guide", []string{"guide"}))
	graphCLIWrite(t, dir, ".okfignore", "/README.md\n")
	report, exit := graphCLIRun(t, bin, dir, "--path=.")
	if exit != 0 || !report.Complete || report.ProfileLoaded || report.IgnoreFile != ".okfignore" ||
		!slices.Equal(report.IgnoredFiles, []string{"README.md"}) {
		t.Fatalf("profile-free ignore policy failed: %+v", report)
	}
	if runtime.GOOS == "windows" {
		return
	}
	// Explicitly ignored symlinks can be pruned, but the policy itself cannot.
	if err := os.Symlink("docs", filepath.Join(dir, "linked")); err != nil {
		t.Fatal(err)
	}
	graphCLIWrite(t, dir, ".okfignore", "/README.md\n/linked/\n")
	report, exit = graphCLIRun(t, bin, dir, "--path=.")
	if exit != 0 || !slices.Contains(report.IgnoredFiles, "linked") {
		t.Fatalf("explicitly pruned link did not pass: %+v", report)
	}
	if err := os.Rename(filepath.Join(dir, ".okfignore"), filepath.Join(dir, "policy")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("policy", filepath.Join(dir, ".okfignore")); err != nil {
		t.Fatal(err)
	}
	report, exit = graphCLIRun(t, bin, dir, "--path=.")
	if exit != 2 || report.Complete {
		t.Fatalf("symlinked policy was accepted: %+v", report)
	}
}
