package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

func TestUnknownSourceIsNotAnEmptyResult(t *testing.T) {
	dir := referenceValidationFixture(t, "", "")
	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()
	for _, tool := range []string{"graph_relationships", "graph_trace", "external_references"} {
		key := "file_path"
		if tool == "external_references" {
			key = "document"
		}
		for _, doc := range []string{"docs/source.md", "./docs/source.md", "source.md", "docs/index.md", "docs/missing.md", filepath.Join(dir, "docs", "source.md")} {
			args := map[string]any{key: doc}
			if tool == "graph_trace" {
				args["direction"] = "downstream"
			}
			if key == "file_path" {
				args[key] = filepath.FromSlash(doc)
			}
			res := callTool(t, srv, tool, args)
			if doc == "docs/source.md" {
				var payload map[string]json.RawMessage
				unmarshalText(t, res, &payload)
				fields := map[string][]string{
					"graph_relationships": {"outgoing", "incoming"},
					"graph_trace":         {"steps"},
					"external_references": {"references"},
				}
				for _, field := range fields[tool] {
					if string(payload[field]) != "[]" {
						t.Errorf("%s.%s: want [], got %s", tool, field, payload[field])
					}
				}
			} else if !res.IsError || !strings.Contains(getTextContent(t, res), "concept not found") {
				t.Errorf("%s accepted %q as a known source: %s", tool, doc, getTextContent(t, res))
			}
		}
	}
}

const headerLinks = `---
type: guide
title: Scenario
description: Header links
tags: [docs, scenarios]
relationships:
  stories: [docs/target.md]
  related: docs/target.md
---
[Body](/docs/target.md)
`

func TestHeaderLinksRoundTrip(t *testing.T) {
	dir := referenceValidationFixture(t, referenceValidationProfile, "")
	graphCLIWrite(t, dir, "docs/source.md", headerLinks)
	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()
	type edge struct {
		Source, Target, Type, Heading string
		Key                           string `json:"relationship_key"`
		Line                          int
		FileLine                      int `json:"file_line"`
	}
	type relationships struct{ Outgoing, Incoming []edge }
	source, target := filepath.FromSlash("docs/source.md"), filepath.FromSlash("docs/target.md")
	var f, b relationships
	unmarshalText(t, callTool(t, srv, "graph_relationships", map[string]any{"file_path": source}), &f)
	unmarshalText(t, callTool(t, srv, "graph_relationships", map[string]any{"file_path": target}), &b)
	if len(f.Outgoing) != 3 || len(b.Incoming) != 3 {
		t.Fatalf("missing occurrences: forward %+v back %+v", f, b)
	}
	for i, e := range f.Outgoing {
		rev := b.Incoming[i]
		if e.Target != target || rev.Source != source || e.Key != rev.Key || e.FileLine != rev.FileLine {
			t.Fatalf("inconsistent projections: %+v %+v", e, rev)
		}
		switch e.Key {
		case "stories":
			if e.Type != "untyped" || rev.Type != "referenced_by" || e.FileLine != 7 || e.Line != 0 {
				t.Fatalf("unmapped header: %+v", e)
			}
		case "related":
			if e.Type != "related" || rev.Type != "related-by" || e.FileLine != 8 || e.Line != 0 {
				t.Fatalf("typed header: %+v", e)
			}
		case "":
			if e.Line != 1 || e.FileLine != 10 {
				t.Fatalf("body: %+v", e)
			}
		default:
			t.Fatalf("unknown key: %+v", e)
		}
	}
}

func TestDeclaredTargetValidation(t *testing.T) {
	dir := referenceValidationFixture(t, "", "")
	graphCLIWrite(t, dir, "docs/source.md", strings.Replace(headerLinks, "  related: docs/target.md", "  related: docs/asset.txt\nexternal_refs: [{relation: verified_by, path: src/check.go, symbol: Run}]", 1))
	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()
	validate := func(mode string, wantError bool) string {
		t.Helper()
		r := callTool(t, srv, "validate_doc", map[string]any{"type": mode})
		if r.IsError != wantError {
			t.Fatalf("%s: got isError=%v: %s", mode, r.IsError, getTextContent(t, r))
		}
		return getTextContent(t, r)
	}
	validate("doc", false)
	var report struct {
		Findings []struct {
			Code, Target string
			FileLine     int `json:"file_line"`
			Blocking     bool
		}
	}
	if err := json.Unmarshal([]byte(validate("all", true)), &report); err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, f := range report.Findings {
		if f.Blocking {
			seen[f.Code] = f.FileLine
		}
	}
	if seen["dangling"] != 8 || seen["missing_external_target"] != 9 || len(seen) != 2 {
		t.Fatalf("missing header/target checks: %+v", report)
	}
	graphCLIWrite(t, dir, "docs/source.md", strings.Replace(headerLinks, "---\n[Body]", "external_refs: [{relation: verified_by, path: src/check.go, symbol: Run}]\n---\n[Body]", 1))
	if !strings.Contains(validate("graph", true), "missing_external_target") {
		t.Fatal("graph omitted missing file")
	}
	graphCLIWrite(t, dir, "src/check.go", "package check\n")
	validate("all", false) // The existence check cannot verify the authored symbol.
	path := filepath.Join(dir, "src/check.go")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0755); err != nil {
		t.Fatal(err)
	}
	validate("all", true)
}

func TestHeaderLinksInFilteredExportAndCLI(t *testing.T) {
	dir := referenceValidationFixture(t, referenceValidationProfile, "")
	write := func(to string) {
		t.Helper()
		graphCLIWrite(t, dir, "docs/source.md", strings.Replace(headerLinks, "related: docs/target.md", "related: "+to, 1))
	}
	bin := buildBinary(t)
	write("docs/absent.md")
	if _, exit := graphCLIRun(t, bin, dir); exit != 1 {
		t.Fatalf("dangling header exit=%d, want 1", exit)
	}
	for _, format := range []string{"text", "dot", "mermaid", "json", "html"} {
		out, diag, exit := renderCLIRun(t, bin, dir, "--render", "--path", "docs", "--render-format", format, "--render-relationship", "related")
		if exit != 0 || !strings.Contains(out, "absent.md") || !strings.Contains(out, "relationship_key") || strings.Contains(out, "body line=0") || strings.Contains(out, "body_line=0") {
			t.Fatalf("%s lost header provenance: exit=%d, %s\n%.500s", format, exit, diag, out)
		}
	}
	write("docs/target.md")
	if _, exit := graphCLIRun(t, bin, dir); exit != 0 {
		t.Fatalf("corrected target exit=%d, want 0", exit)
	}
	graphCLIWrite(t, dir, "docs/source.md", strings.Replace(headerLinks, "---\n[Body]", "external_refs: [{relation: implemented_by, path: src/app.js}]\n---\n[Body]", 1))
	missing, exit := graphCLIRun(t, bin, dir)
	if exit != 1 {
		t.Fatalf("missing external target exit=%d, want 1", exit)
	}
	graphCLIWrite(t, dir, "src/app.js", "// regular file outside documentation scope\n")
	present, exit := graphCLIRun(t, bin, dir)
	if exit != 0 {
		t.Fatalf("existing external target exit=%d, want 0", exit)
	}
	if missing.InputSHA256 == "" || present.InputSHA256 == "" || missing.InputSHA256 == present.InputSHA256 {
		t.Fatal("external target existence did not change the validation digest")
	}
}

func TestMalformedSourceCannotHideIncomingLinks(t *testing.T) {
	dir := referenceValidationFixture(t, "", "")
	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()
	source, target := filepath.FromSlash("docs/source.md"), filepath.FromSlash("docs/target.md")
	// Foreign Markdown without an OKF type can use relationships for other purposes.
	graphCLIWrite(t, dir, "docs/foreign.md", "---\nrelationships: [foreign]\n---\n")
	graphCLIWrite(t, dir, "docs/ordinary.md", "# About\n")
	queries := []struct{ tool, direction string }{
		{"graph_relationships", "incoming"},
		{"graph_trace", "upstream"},
	}
	query := func(valid bool) {
		t.Helper()
		for _, q := range queries {
			r := callTool(t, srv, q.tool, map[string]any{"file_path": target, "direction": q.direction})
			if !valid {
				message := getTextContent(t, r)
				if !r.IsError || !strings.Contains(message, "source.md") || !strings.Contains(message, "validate_doc") {
					t.Errorf("%s concealed malformed source: %s", q.tool, message)
				}
				continue
			}
			var result struct {
				Incoming []struct{ Source string }
				Steps    []struct{ Node string }
			}
			unmarshalText(t, r, &result)
			if q.tool == "graph_relationships" && (len(result.Incoming) != 1 || result.Incoming[0].Source != source) {
				t.Fatalf("%s lost source: %v", q.tool, result)
			}
			if q.tool == "graph_trace" && (len(result.Steps) != 1 || result.Steps[0].Node != source) {
				t.Fatalf("%s lost source: %v", q.tool, result)
			}
		}
	}
	body := "[Body](/docs/target.md)\n"
	graphCLIWrite(t, dir, "docs/source.md", referenceValidationDocument(body))
	query(true)
	for _, invalid := range []string{"relationships: [x]", "relationships: null", "relationships: {stories: ../bad.md}"} {
		graphCLIWrite(t, dir, "docs/source.md", strings.Replace(referenceValidationDocument(body), "type: guide", "type: guide\n"+invalid, 1))
		query(false)
		if r := callTool(t, srv, "graph_concept", map[string]any{"file_path": target}); r.IsError {
			t.Fatalf("ordinary navigation failed: %s", getTextContent(t, r))
		}
	}
	graphCLIWrite(t, dir, "docs/source.md", referenceValidationDocument(body))
	query(true) // Same server, no lingering error after a repair.
}
