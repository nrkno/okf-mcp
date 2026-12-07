package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/parser"
	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

const foreignReferenceMetadata = "---\ntitle: Other format\nexternal_refs:\n  homepage: https://example.org\n---\n"

func TestMCPExternalReferenceNavigation(t *testing.T) {
	dir := t.TempDir()
	graphCLIWrite(t, dir, "docs/foreign.md", foreignReferenceMetadata)
	graphCLIWrite(t, dir, "docs/a.md", "---\ntype: guide\nexternal_refs:\n  - {relation: verified_by, path: tests/check.py, symbol: test_one}\n  - {relation: implemented_by, path: app.py}\n---\n")
	graphCLIWrite(t, dir, "docs/b.md", "---\ntype: guide\nexternal_refs:\n  - {relation: verified_by, path: tests/check.py, symbol: test_two}\n---\n")
	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()
	first := parser.ExternalReference{Document: "docs/a.md", Relation: "implemented_by", Path: "app.py"}
	second := parser.ExternalReference{Document: "docs/a.md", Relation: "verified_by", Path: "tests/check.py", Symbol: "test_one"}
	third := parser.ExternalReference{Document: "docs/b.md", Relation: "verified_by", Path: "tests/check.py", Symbol: "test_two"}
	for _, tc := range []struct {
		args map[string]any
		want []parser.ExternalReference
	}{
		{map[string]any{"expected_root": dir}, []parser.ExternalReference{first, second, third}},
		{map[string]any{"document": "docs/a.md"}, []parser.ExternalReference{first, second}},
		{map[string]any{"path": "tests/check.py"}, []parser.ExternalReference{second, third}},
		{map[string]any{"path": "tests/check.py", "symbol": "test_two", "relation": "verified_by"}, []parser.ExternalReference{third}},
		{map[string]any{"path": "tests/check.py", "symbol": "test"}, []parser.ExternalReference{}},
	} {
		result := callTool(t, srv, "external_references", tc.args)
		if result.IsError || result.StructuredContent == nil {
			t.Fatalf("args %+v: %+v", tc.args, result)
		}
		var got struct {
			References  []parser.ExternalReference `json:"references"`
			InputSHA256 string                     `json:"input_sha256"`
		}
		if err := json.Unmarshal([]byte(getTextContent(t, result)), &got); err != nil {
			t.Fatal(err)
		}
		if got.References == nil || !slices.Equal(got.References, tc.want) || len(got.InputSHA256) != 64 {
			t.Errorf("args %+v: got %+v, want %+v", tc.args, got, tc.want)
		}
	}

	// Explicit validation still checks every selected file, including the other format.
	validation := callTool(t, srv, "validate_doc", map[string]any{"type": "doc", "file_path": "docs/foreign.md"})
	if !validation.IsError || !strings.Contains(getTextContent(t, validation), "external_refs") {
		t.Fatalf("single-document validation accepted foreign metadata: %+v", validation)
	}

	// A declaration adds neither an external target nor an edge between OKF concepts.
	edges := callTool(t, srv, "graph_relationships", map[string]any{"file_path": filepath.Join("docs", "a.md")})
	var rels struct {
		Outgoing []any `json:"outgoing"`
		Incoming []any `json:"incoming"`
	}
	unmarshalText(t, edges, &rels)
	if len(rels.Outgoing)+len(rels.Incoming) != 0 {
		t.Fatalf("external targets changed concept graph: %+v", rels)
	}

	for _, args := range []map[string]any{
		{"expected_root": filepath.Join(dir, "other")}, {"expected_root": "."}, {"expected_root": dir + string(filepath.Separator) + "."}, {"path": []string{"app.py"}}, {"wrong": "typo"},
	} {
		if result := callTool(t, srv, "external_references", args); !result.IsError {
			t.Fatalf("invalid filters %+v accepted: %+v", args, result)
		}
	}
	graphCLIWrite(t, dir, "docs/b.md", "---\ntype: guide\nexternal_refs: [{relation: broken}]\n---\n")
	result := callTool(t, srv, "external_references", map[string]any{})
	if !result.IsError || !strings.Contains(getTextContent(t, result), "external_refs") {
		t.Fatalf("malformed document disappeared from the query: %+v", result)
	}
}

func TestCLIInvalidExternalReferencesBlockValidation(t *testing.T) {
	dir := t.TempDir()
	graphCLIWrite(t, dir, "docs/requirement.md", "---\ntype: guide\ntitle: Example\ndescription: Test\ntags: [a, b]\nexternal_refs: [{relation: verified_by, path: ../outside}]\n---\n")
	bin := buildBinary(t)
	for _, mode := range []string{"--validate", "--validate-docs", "--validate-graph"} {
		report, exit := graphCLIRunMode(t, bin, dir, mode)
		if exit != 1 || report.Summary.Blocking != 1 {
			t.Fatalf("%s exit=%d: %+v", mode, exit, report)
		}
		found := false
		for _, finding := range report.Findings {
			if finding.Blocking && finding.Code == "E2" && strings.Contains(finding.Message, "external_refs") {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s missing declaration diagnostic: %+v", mode, report)
		}
	}
}

func TestCLIExternalReferencesCapturedPaths(t *testing.T) {
	dir := t.TempDir()
	const source = "docs/nested/source.md"
	const foreign = "docs/foreign.md"
	graphCLIWrite(t, dir, foreign, foreignReferenceMetadata)
	graphCLIWrite(t, dir, source, "---\ntype: guide\nexternal_refs: [{relation: verified_by, path: tests/check.py, symbol: test_one}]\n---\n")
	graphCLIWrite(t, dir, "docs/other.md", "---\ntype: note\nexternal_refs: [{relation: implemented_by, path: src/other.go}]\n---\n")
	bin := buildBinary(t)
	out, diag, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=json", "--render-type=guide")
	if exit != 0 {
		t.Fatalf("filtered capture failed: %s", diag)
	}
	got := readRenderView(t, out)
	if got.View.Original.Concepts != 2 || len(got.Nodes) != 1 || got.Nodes[0].FilePath != filepath.FromSlash(source) ||
		!slices.Equal(got.UnindexedFiles, []string{filepath.FromSlash(foreign)}) {
		t.Fatalf("wrong captured identities: %s", out)
	}
	var records struct {
		References []parser.ExternalReference `json:"external_refs"`
	}
	if err := json.Unmarshal([]byte(out), &records); err != nil {
		t.Fatal(err)
	}
	want := parser.ExternalReference{Document: source, Relation: "verified_by", Path: "tests/check.py", Symbol: "test_one"}
	if !slices.Equal(records.References, []parser.ExternalReference{want}) {
		t.Fatalf("filtered references: got %+v, want %+v", records.References, want)
	}

	graphCLIWrite(t, dir, foreign, strings.Replace(foreignReferenceMetadata, "title:", "type: guide\ntitle:", 1))
	out, diag, exit = renderCLIRun(t, bin, dir, "--render", "--render-format=json", "--render-type=guide")
	if exit == 0 || out != "" || !strings.Contains(diag, "external_refs") || !strings.Contains(diag, "foreign.md") {
		t.Fatalf("admitted malformed declaration: exit=%d stdout=%s stderr=%s", exit, out, diag)
	}
}
