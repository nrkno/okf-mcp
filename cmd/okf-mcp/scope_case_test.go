package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

// Exercise the actual filesystem, executable and MCP transport. Do not
// simulate case-insensitive lookup by changing the matcher or mocking Stat.
func TestScopeCaseAliases(t *testing.T) {
	dir := graphCLIFixture(t)
	doc := frontmatter("anchor", "Ignored concept", "Excluded from this corpus", []string{"scope"})
	graphCLIWrite(t, dir, "generated/guide.md", doc)
	graphCLIWrite(t, dir, "docs/ignored.md", doc)
	graphCLIWrite(t, dir, ".okfignore", "/README.md\n/generated/\n/docs/ignored.md\n")

	caseAlias := func(original, alternate string) bool {
		t.Helper()
		actual, err := os.Lstat(filepath.Join(dir, original))
		if err != nil {
			t.Fatal(err)
		}
		alias, err := os.Lstat(filepath.Join(dir, alternate))
		if os.IsNotExist(err) {
			return false
		}
		if err != nil {
			t.Fatal(err)
		}
		if !os.SameFile(actual, alias) {
			t.Fatalf("case-variant fixture unexpectedly resolves to a different entry: %s", alternate)
		}
		return true
	}

	dirAlias := caseAlias("generated", "GENERATED")
	fileAlias := caseAlias("docs/ignored.md", "docs/IGNORED.md")
	parentAlias := caseAlias("docs", "DOCS")
	t.Logf("native case aliases: directory=%v file=%v parent=%v", dirAlias, fileAlias, parentAlias)
	if os.Getenv("OKF_TEST_REQUIRE_CASE_INSENSITIVE") == "1" && !(dirAlias && fileAlias && parentAlias) {
		t.Fatal("this qualification requires actual case-insensitive filesystem lookup")
	}

	bin := buildBinary(t)
	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()

	report, exit := graphCLIRun(t, bin, dir, "--path=.", "--require-profile")
	if exit != 0 || !report.Complete || report.Summary.Files != 4 ||
		!slices.Equal(report.IgnoredDirectories, []string{"generated"}) ||
		!slices.Equal(report.IgnoredFiles, []string{"README.md", "docs/ignored.md"}) {
		t.Fatalf("root discovery must exclude the actual entries: exit=%d report=%+v", exit, report)
	}

	requireRejected := func(path, message string) {
		t.Helper()
		report, exit := graphCLIRunMode(t, bin, dir, "--validate-docs", "--path="+path)
		if exit != 2 || report.Complete || report.Summary.Files != 0 {
			t.Fatalf("validation admitted %q: exit=%d report=%+v", path, exit, report)
		}
		graphCLIRequireFinding(t, report, "INCOMPLETE", message)
		out, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=json", "--path="+path)
		if exit != 2 || out != "" || !strings.Contains(diagnostic, message) {
			t.Fatalf("render admitted %q: exit=%d output=%s stderr=%s", path, exit, out, diagnostic)
		}
	}
	requireFileRejected := func(path, message string) {
		t.Helper()
		wire := mcpValidate(t, srv, map[string]any{"type": "doc", "file_path": path}, "incomplete")
		if wire.Complete || wire.Summary.Files != 0 {
			t.Fatalf("MCP admitted %q: %+v", path, wire)
		}
		graphCLIRequireFinding(t, wire.graphCLIReport, "INCOMPLETE", message)
	}

	requireRejected("generated", "ignored by .okfignore")
	requireFileRejected("docs/ignored.md", "ignored by .okfignore")
	requireFileRejected("generated/guide.md", "ignored by .okfignore")

	if dirAlias {
		requireRejected("GENERATED", "on-disk spelling")
		requireFileRejected("GENERATED/guide.md", "on-disk spelling")
	} else {
		// The same lexical pattern must NOT hide a distinct directory.
		graphCLIWrite(t, dir, "GENERATED/guide.md", frontmatter("anchor", "Distinct directory", "Retained concept", []string{"scope"}))
		report, exit := graphCLIRunMode(t, bin, dir, "--validate-docs", "--path=GENERATED")
		if exit != 0 || !report.Complete || report.Summary.Files != 1 {
			t.Fatalf("distinct uppercase directory rejected: exit=%d report=%+v", exit, report)
		}
		out, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=json", "--path=GENERATED")
		if exit != 0 {
			t.Fatalf("distinct uppercase scope failed to render: %s", diagnostic)
		}
		export := renderCLIRead(t, out)
		if len(export.Nodes) != 1 || export.Nodes[0].FilePath != filepath.Join("GENERATED", "guide.md") {
			t.Fatalf("wrong graph membership: %+v", export.Nodes)
		}
	}

	if fileAlias {
		requireFileRejected("docs/IGNORED.md", "on-disk spelling")
	} else {
		// Distinct names remain individually addressable on case-sensitive
		// filesystems, including the actual MCP single-file entry point.
		graphCLIWrite(t, dir, "docs/IGNORED.md", frontmatter("anchor", "Distinct filename", "Retained concept", []string{"scope"}))
		wire := mcpValidate(t, srv, map[string]any{"type": "doc", "file_path": "docs/IGNORED.md"}, "passed")
		if wire.Summary.Files != 1 {
			t.Fatalf("distinct uppercase file was not validated: %+v", wire)
		}
		requireFileRejected("docs/ignored.md", "ignored by .okfignore")
	}
	if parentAlias {
		requireFileRejected("DOCS/ignored.md", "on-disk spelling")
	}
	// Canonical spelling of a retained scope must work on either filesystem.
	report, exit = graphCLIRunMode(t, bin, dir, "--validate-docs", "--path=docs")
	if exit != 0 || !report.Complete {
		t.Fatalf("retained canonical scope rejected: exit=%d report=%+v", exit, report)
	}
}
