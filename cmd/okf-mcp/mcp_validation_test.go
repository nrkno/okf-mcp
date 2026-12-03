package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mark3labs/mcp-go/mcptest"
	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

type mcpValidationWireReport struct {
	Type string `json:"type"`
	graphCLIReport
}

func mcpValidate(t *testing.T, srv *mcptest.Server, args any, status string) mcpValidationWireReport {
	t.Helper()
	result := callTool(t, srv, "validate_doc", args)
	text := getTextContent(t, result)
	var report mcpValidationWireReport
	if err := json.Unmarshal([]byte(text), &report); err != nil {
		t.Fatalf("invalid JSON report: %v\n%s", err, text)
	}
	if report.Status != status || result.IsError != (status != "passed") {
		t.Fatalf("status=%q isError=%v, want status=%q: %s", report.Status, result.IsError, status, text)
	}
	if status == "passed" && (!report.Complete || report.Summary.Blocking != 0) {
		t.Fatalf("successful result must be complete with no blocking findings: %s", text)
	}
	if result.StructuredContent == nil {
		t.Fatal("missing structuredContent")
	}
	structured, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var fromText, fromStructured any
	if err := json.Unmarshal([]byte(text), &fromText); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(structured, &fromStructured); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(fromText, fromStructured) {
		t.Fatalf("text and structuredContent disagree: %s\n%s", text, structured)
	}
	return report
}

func TestMCPValidationModesAndFailures(t *testing.T) {
	dir := graphCLIFixture(t)
	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()
	for _, typ := range []string{"docs", "profile", "graph", "all"} {
		t.Run(typ, func(t *testing.T) {
			report := mcpValidate(t, srv, map[string]any{"type": typ, "path": "docs"}, "passed")
			wantMode := typ
			if typ == "docs" {
				wantMode = "documents"
			}
			if report.Type != typ || report.Mode != wantMode || !report.ProfileLoaded {
				t.Fatalf("wrong selected operation: %+v", report)
			}
		})
	}
	graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement("# Retry\n"))
	mcpValidate(t, srv, map[string]any{"path": "docs"}, "passed") // default docs
	for _, typ := range []string{"graph", "all"} {
		report := mcpValidate(t, srv, map[string]any{"type": typ, "path": "docs"}, "violations")
		graphCLIRequireFinding(t, report.graphCLIReport, "cardinality_violation", "requirement-has-source")
	}
	graphCLIWrite(t, dir, ".okf-profile.yaml", "concept_types: [\n")
	mcpValidate(t, srv, map[string]any{"type": "profile"}, "violations")
}

func TestMCPValidationWithoutProfile(t *testing.T) {
	dir := graphCLIFixture(t)
	if err := os.Remove(filepath.Join(dir, ".okf-profile.yaml")); err != nil {
		t.Fatal(err)
	}
	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()
	report := mcpValidate(t, srv, map[string]any{"type": "all", "path": "docs"}, "passed")
	if report.ProfileLoaded || report.ProfileRequired || report.TypeVocabularyChecked || len(report.ChecksSkipped) == 0 {
		t.Fatalf("missing profile must be disclosed: %+v", report)
	}
	graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement("[Missing](/docs/missing.md)\n"))
	mcpValidate(t, srv, map[string]any{"type": "docs", "path": "docs"}, "passed")
	for _, typ := range []string{"all", "graph"} {
		report := mcpValidate(t, srv, map[string]any{"type": typ, "path": "docs"}, "violations")
		graphCLIRequireFinding(t, report.graphCLIReport, "dangling", "does not resolve")
	}
	mcpValidate(t, srv, map[string]any{"type": "all", "path": "docs", "require_profile": true}, "incomplete")
	mcpValidate(t, srv, map[string]any{"type": "profile"}, "incomplete")
	mcpValidate(t, srv, map[string]any{"profile": "absent.yaml", "path": "docs"}, "incomplete")
}

func TestMCPValidationInventoriesMalformedFilesAndReservedFormats(t *testing.T) {
	dir := t.TempDir()
	graphCLIWrite(t, dir, "index.md", "# Documentation\n")
	graphCLIWrite(t, dir, "log.md", "---\ntype: Log\n---\n# Changes\n")
	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()
	mcpValidate(t, srv, nil, "passed")
	mcpValidate(t, srv, map[string]any{"file_path": "index.md"}, "passed")
	graphCLIWrite(t, dir, "bad.md", "---\ntitle: Missing type\n---\n")
	graphCLIWrite(t, dir, "missing.md", "# Missing frontmatter\n")
	report := mcpValidate(t, srv, nil, "violations")
	if report.Summary.Files != 4 || report.Summary.Errors != 2 {
		t.Fatalf("malformed files disappeared from bulk validation: %+v", report)
	}
	graphCLIRequireFinding(t, report.graphCLIReport, "E1", "frontmatter")
	graphCLIRequireFinding(t, report.graphCLIReport, "E2", "type")
	graphCLIWrite(t, dir, "index.md", "---\ntype: index\n---\n")
	mcpValidate(t, srv, map[string]any{"file_path": "index.md"}, "violations")
	graphCLIWrite(t, dir, "log.md", "---\ntype: wrong\n---\n")
	mcpValidate(t, srv, map[string]any{"file_path": "log.md"}, "violations")
}

func TestMCPValidationWarningAndVocabularyPolicy(t *testing.T) {
	dir := t.TempDir()
	graphCLIWrite(t, dir, "note.md", frontmatter("note", "", "Description", []string{"one", "two"}))
	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()
	report := mcpValidate(t, srv, map[string]any{"file_path": "note.md"}, "violations")
	if report.Summary.Errors != 0 || report.Summary.Warnings != 1 {
		t.Fatalf("metadata warning should fail without manufacturing an error: %+v", report)
	}
	graphCLIWrite(t, dir, "note.md", frontmatter("note", "Note", "Description", []string{"one"}))
	report = mcpValidate(t, srv, nil, "passed")
	if report.Summary.Notifications != 1 {
		t.Fatalf("informational finding should be preserved: %+v", report)
	}
	for _, args := range []map[string]any{
		{"known_types": []string{"other"}},
		{"file_path": "note.md", "known_types": []string{"other"}},
	} {
		report := mcpValidate(t, srv, args, "violations")
		graphCLIRequireFinding(t, report.graphCLIReport, "W3", "note")
		if !report.TypeVocabularyChecked || report.ProfileLoaded {
			t.Fatalf("explicit vocabulary usage must be disclosed: %+v", report)
		}
	}
	graphCLIWrite(t, dir, ".okf-profile.yaml", "version: '1.0'\nconcept_types:\n  - name: other\n")
	report = mcpValidate(t, srv, map[string]any{"known_types": []string{"note", "other"}}, "violations")
	graphCLIRequireFinding(t, report.graphCLIReport, "W3", "note")
}

func TestMCPValidationArgumentsAndContainment(t *testing.T) {
	dir := graphCLIFixture(t)
	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()
	cases := []map[string]any{
		{"type": "unknown"}, {"type": nil}, {"require_profile": "true"},
		{"enable_hidden": "true"}, {"known_types": "anchor"}, {"known_types": []any{1}},
		{"type": "graph", "known_types": []string{"anchor"}},
		{"type": "graph", "file_path": "docs/anchor.md"},
		{"file_path": "docs/anchor.md", "path": "."},
		{"file_path": "../outside.md"}, {"path": ".."},
		{"profile": "../outside.yaml"}, {"file_path": "docs/absent.md"},
		{"timeout": "never"}, {"timeout": "0s"}, {"timeout": "1ns"},
		{"require_profiles": true},
	}
	for _, args := range cases {
		data, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(string(data), func(t *testing.T) { mcpValidate(t, srv, args, "incomplete") })
	}
	for _, args := range []any{[]any{}, "garbage", 1, true} {
		data, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		t.Run("non-object-"+string(data), func(t *testing.T) {
			report := mcpValidate(t, srv, args, "incomplete")
			graphCLIRequireFinding(t, report.graphCLIReport, "INCOMPLETE", "arguments must be an object")
		})
	}
	outside := t.TempDir()
	graphCLIWrite(t, outside, "outside.md", frontmatter("anchor", "Outside", "Outside root", []string{"one", "two"}))
	graphCLIWrite(t, outside, "profile.yaml", graphCLIProfile)
	if err := os.Symlink(outside, filepath.Join(dir, "escape")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	mcpValidate(t, srv, map[string]any{"file_path": "escape/outside.md"}, "incomplete")
	mcpValidate(t, srv, map[string]any{"profile": "escape/profile.yaml"}, "incomplete")
}

func TestMCPValidationUsesServerConfigurationAndFreshProfile(t *testing.T) {
	dir := t.TempDir()
	graphCLIWrite(t, dir, "note.md", frontmatter("note", "Note", "A note", []string{"one", "two"}))
	graphCLIWrite(t, dir, ".hidden/bad.md", "# Missing metadata\n")
	graphCLIWrite(t, dir, "custom.yaml", "version: '1.0'\nconcept_types:\n  - name: note\n")
	srv := newFixtureServer(t, dir, scanner.ScanOptions{EnableHidden: true})
	defer srv.Close()
	previous := validationProfilePath
	validationProfilePath = "custom.yaml"
	t.Cleanup(func() { validationProfilePath = previous })
	report := mcpValidate(t, srv, nil, "violations")
	if !report.ProfileLoaded || report.Summary.Files != 2 {
		t.Fatalf("server profile and hidden setting were not used: %+v", report)
	}
	mcpValidate(t, srv, map[string]any{"enable_hidden": false}, "passed")
	graphCLIWrite(t, dir, "custom.yaml", "version: '1.0'\nconcept_types:\n  - name: changed\n")
	report = mcpValidate(t, srv, map[string]any{"enable_hidden": false}, "violations")
	graphCLIRequireFinding(t, report.graphCLIReport, "W3", "note")
}
