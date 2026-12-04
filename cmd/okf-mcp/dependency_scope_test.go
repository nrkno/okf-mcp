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

func TestDependencyScopeCLIAndMCP(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks requires additional privileges on Windows")
	}
	bin := buildBinary(t)
	dir := graphCLIFixture(t)
	if err := os.Remove(filepath.Join(dir, "README.md")); err != nil {
		t.Fatal(err)
	}
	graphCLIWrite(t, dir, "node_modules/pkg/README.md", "# Third-party readme\n")
	graphCLIWrite(t, dir, "node_modules/pkg/anchor.md", frontmatter("anchor", "Third-party concept", "Excluded dependency", []string{"dependency"}))
	graphCLIWrite(t, dir, "nested/generated/README.md", "# Generated output\n")
	if err := os.Symlink(".", filepath.Join(dir, "node_modules", "node_modules")); err != nil {
		t.Fatal(err)
	}
	good := "## Derived from\n\n[Source](/docs/anchor.md)\n"
	graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement(good+
		"\n[Missing](/docs/missing.md)\n[Excluded](/node_modules/pkg/anchor.md)\n"))
	srv := newFixtureServer(t, dir, scanner.ScanOptions{ExcludeDirs: []string{"generated"}})
	defer srv.Close()

	wantExcluded := []string{"nested/generated", "node_modules"}
	report, exit := graphCLIRun(t, bin, dir, "--path=.", "--exclude-dir", "generated", "--require-profile")
	if exit != 1 || !report.Complete || report.Summary.Files != 4 ||
		!reflect.DeepEqual(report.ExcludedDirectories, wantExcluded) ||
		!slices.Contains(report.ChecksCompleted, "dangling") || len(report.ChecksNotCompleted) != 0 {
		t.Fatalf("root validation must finish and find violations: exit=%d report=%+v", exit, report)
	}
	wire := mcpValidate(t, srv, map[string]any{"require_profile": true}, "violations")
	if !reflect.DeepEqual(report, wire.graphCLIReport) {
		t.Fatalf("CLI and MCP validation differ: %+v / %+v", report, wire.graphCLIReport)
	}

	out, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=json", "--exclude-dir", "generated", "--require-profile")
	if exit != 0 {
		t.Fatalf("render must retain broken relationships: exit=%d, stderr=%s", exit, diagnostic)
	}
	export := renderCLIRead(t, out)
	if len(export.Nodes) != 2 || len(export.Edges) != 1 || len(export.Dangling) != 2 ||
		!reflect.DeepEqual(export.ExcludedDirs, wantExcluded) {
		t.Fatalf("incorrect captured graph: %+v", export)
	}
	var targets []string
	for _, finding := range report.Findings {
		if finding.Code != "dangling" {
			continue
		}
		matched := false
		for _, ref := range export.Dangling {
			if ref.Source == finding.File && ref.Target == finding.Target &&
				ref.Heading == finding.Heading && ref.Line == finding.BodyLine {
				matched = true
				break
			}
		}
		if !finding.Blocking || !matched {
			t.Fatalf("dangling validation and export provenance differ: %+v", finding)
		}
		targets = append(targets, finding.Target)
	}
	slices.Sort(targets)
	if !slices.Equal(targets, []string{"/docs/missing.md", "/node_modules/pkg/anchor.md"}) {
		t.Fatalf("missing dangling findings: %v", targets)
	}
	list := callTool(t, srv, "list_docs", map[string]any{})
	listText := getTextContent(t, list)
	if list.IsError || strings.Contains(listText, "Third-party concept") ||
		!strings.Contains(listText, "Retry requests") {
		t.Fatalf("MCP navigation did not use the same exclusions: %s", listText)
	}

	graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement(good))
	report, exit = graphCLIRun(t, bin, dir, "--path=.", "--exclude-dir", "generated", "--require-profile")
	if exit != 0 || !report.Complete || report.Summary.Blocking != 0 {
		t.Fatalf("corrected corpus must pass: exit=%d report=%+v", exit, report)
	}
	mcpValidate(t, srv, map[string]any{"require_profile": true}, "passed")

	// Direct scope selection cannot bypass the dependency exclusion.
	report, exit = graphCLIRun(t, bin, dir, "--path=node_modules/pkg", "--require-profile")
	if exit != 2 || report.Complete {
		t.Fatalf("excluded scope must fail: exit=%d report=%+v", exit, report)
	}
	graphCLIRequireFinding(t, report, "INCOMPLETE", "excluded directory")
	if !slices.Contains(report.ChecksNotCompleted, "dangling") {
		t.Fatalf("excluded scope did not disclose unfinished graph checks: %+v", report)
	}

	if err := os.Symlink("docs", filepath.Join(dir, "linked-docs")); err != nil {
		t.Fatal(err)
	}
	report, exit = graphCLIRun(t, bin, dir, "--path=.", "--exclude-dir", "generated", "--require-profile")
	if exit != 2 || report.Complete || !slices.Contains(report.ChecksNotCompleted, "dangling") ||
		slices.Contains(report.ChecksCompleted, "dangling") {
		t.Fatalf("real scope failure must disclose unfinished graph checks: exit=%d report=%+v", exit, report)
	}
	graphCLIRequireFinding(t, report, "INCOMPLETE", "unsupported symbolic link")
	wire = mcpValidate(t, srv, map[string]any{"require_profile": true}, "incomplete")
	if !reflect.DeepEqual(report, wire.graphCLIReport) {
		t.Fatalf("CLI/MCP incomplete checks differ: %+v / %+v", report, wire.graphCLIReport)
	}
}
