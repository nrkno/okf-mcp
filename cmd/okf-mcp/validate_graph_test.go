package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// Keep this wire representation independent of the command implementation:
// consumers must be able to trust the JSON result and the process exit code.
type graphCLIReport struct {
	SchemaVersion         int    `json:"schema_version"`
	Mode                  string `json:"mode"`
	Complete              bool   `json:"complete"`
	Status                string `json:"status"`
	ProfileLoaded         bool   `json:"profile_loaded"`
	ProfileRequired       bool   `json:"profile_required"`
	TypeVocabularyChecked bool   `json:"type_vocabulary_checked"`
	ExcludedDirectories   []string `json:"excluded_directories"`
	IgnoreFile            string   `json:"ignore_file"`
	IgnoredFiles          []string `json:"ignored_files"`
	IgnoredDirectories    []string `json:"ignored_directories"`
	InputSHA256           string   `json:"input_sha256"`
	ChecksCompleted       []string `json:"checks_completed"`
	ChecksNotCompleted    []string `json:"checks_not_completed"`
	ChecksSkipped         []struct {
		Check  string `json:"check"`
		Reason string `json:"reason"`
	} `json:"checks_skipped"`
	Findings []struct {
		Code     string `json:"code"`
		Severity string `json:"severity"`
		File     string `json:"file"`
		Target   string `json:"target"`
		Heading  string `json:"heading"`
		Line     int    `json:"line"`
		BodyLine int    `json:"body_line"`
		Message  string `json:"message"`
		Blocking bool   `json:"blocking"`
	} `json:"findings"`
	Summary struct {
		Files         int `json:"files"`
		Documents     int `json:"documents"`
		Reserved      int `json:"reserved"`
		Errors        int `json:"errors"`
		Warnings      int `json:"warnings"`
		Notifications int `json:"notifications"`
		Blocking      int `json:"blocking"`
	} `json:"summary"`
	InvariantMatches []struct {
		ID         string `json:"id"`
		SourceType string `json:"source_type"`
		Matched    int    `json:"matched"`
	} `json:"invariant_matches"`
}

const graphCLIProfile = `name: structural-checks
version: "1.0"
concept_types:
  - name: anchor
  - name: requirement
  - name: future-record
relationships:
  - name: derived-from
    heading_aliases: [Derived from]
    inverse: derives
    allowed_source_types: [requirement, future-record]
    allowed_target_types: [anchor]
invariants:
  - id: requirement-has-source
    source_type: requirement
    relationship: derived-from
    direction: outgoing
    min: 1
    max: 1
    severity: warning
  - id: future-record-has-source
    source_type: future-record
    relationship: derived-from
    direction: outgoing
    min: 1
    max: 1
    severity: error
`

func graphCLIWrite(t *testing.T, dir, path, content string) {
	t.Helper()
	abs := filepath.Join(dir, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func graphCLIRequirement(body string) string {
	return frontmatter("requirement", "Retry requests", "Bound request retries", []string{"reliability", "requests"}) + body
}

func graphCLIFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	graphCLIWrite(t, dir, ".okf-profile.yaml", graphCLIProfile)
	graphCLIWrite(t, dir, "README.md", "# Repository guidance outside the selected documentation corpus\n")
	graphCLIWrite(t, dir, "docs/index.md", "# Documentation\n")
	graphCLIWrite(t, dir, "docs/log.md", "---\ntype: Log\n---\n# Changes\n")
	graphCLIWrite(t, dir, "docs/anchor.md", frontmatter("anchor", "Reliable requests", "Requests should be reliable", []string{"reliability", "requests"}))
	graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement("## Derived from\n\n[Source](/docs/anchor.md)\n"))
	return dir
}

func graphCLIRun(t *testing.T, bin, dir string, args ...string) (graphCLIReport, int) {
	t.Helper()
	return graphCLIRunMode(t, bin, dir, "--validate", args...)
}

func graphCLIRunMode(t *testing.T, bin, dir, mode string, args ...string) (graphCLIReport, int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	allArgs := append([]string{mode, "--path", "docs", "--format", "json"}, args...)
	cmd := exec.CommandContext(ctx, bin, allArgs...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("validator did not terminate: %v\nstderr: %s", ctx.Err(), stderr.String())
	}
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatalf("run validator: %v\nstderr: %s", err, stderr.String())
	}
	exit := cmd.ProcessState.ExitCode()
	var report graphCLIReport
	decoder := json.NewDecoder(&stdout)
	if err := decoder.Decode(&report); err != nil {
		t.Fatalf("exit %d did not produce a JSON report: %v\nstdout: %s\nstderr: %s", exit, err, stdout.String(), stderr.String())
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		t.Fatalf("stdout contains trailing output: %v; value=%v", err, extra)
	}
	if report.SchemaVersion != 1 {
		t.Errorf("schema_version = %d, want 1", report.SchemaVersion)
	}
	if exit == 0 && !report.Complete {
		t.Error("success must establish completion of all selected checks")
	}
	if len(args) == 0 {
		wantMode := map[string]string{"--validate": "all", "--validate-docs": "documents", "--validate-profile": "profile", "--validate-graph": "graph"}[mode]
		if report.Mode != wantMode {
			t.Errorf("mode = %q, want %q", report.Mode, wantMode)
		}
	}
	if report.Findings == nil {
		t.Error("findings must be a JSON array, including when empty")
	}
	wantStatus := map[int]string{0: "passed", 1: "violations", 2: "incomplete"}[exit]
	if wantStatus == "" || report.Status != wantStatus {
		t.Errorf("exit=%d status=%q, want status=%q", exit, report.Status, wantStatus)
	}
	if exit == 0 && ((report.ProfileRequired && !report.ProfileLoaded) || report.Summary.Blocking != 0) {
		t.Errorf("success without a required profile or with blocking findings: %+v", report)
	}
	if exit == 0 && !report.ProfileLoaded && len(report.ChecksSkipped) == 0 {
		t.Error("success without a profile must disclose unavailable checks")
	}
	if exit == 1 && report.Summary.Blocking == 0 {
		t.Error("violation exit must report at least one blocking finding")
	}
	return report, exit
}

func graphCLIRequireFinding(t *testing.T, report graphCLIReport, code, message string) {
	t.Helper()
	for _, finding := range report.Findings {
		if (code == "" || finding.Code == code) && strings.Contains(strings.ToLower(finding.Message), strings.ToLower(message)) && finding.Blocking {
			return
		}
	}
	t.Errorf("no blocking finding matching code=%q message=%q: %+v", code, message, report.Findings)
}

func TestCLI_ValidationModes(t *testing.T) {
	bin := buildBinary(t)

	t.Run("graph advisories remain visible without inventing obligations", func(t *testing.T) {
		dir := graphCLIFixture(t)
		profileText := strings.Replace(graphCLIProfile, "invariants:\n", "  - name: supersedes\n    heading_aliases: [Supersedes]\n    inverse: superseded_by\ninvariants:\n", 1)
		// The shared graph enables its supersession advisory when an outgoing
		// invariant identifies that relationship, even with an unlimited bound.
		profileText += "  - id: historical-links\n    source_type: '*'\n    relationship: supersedes\n    direction: outgoing\n    min: 0\n    max: -1\n    severity: notification\n"
		graphCLIWrite(t, dir, ".okf-profile.yaml", profileText)
		graphCLIWrite(t, dir, "docs/old.md", frontmatter("anchor", "Old source", "Historical source", []string{"history", "source"}))
		graphCLIWrite(t, dir, "docs/spare.md", frontmatter("anchor", "Spare source", "An unlinked source", []string{"history", "source"}))
		graphCLIWrite(t, dir, "docs/anchor.md", frontmatter("anchor", "Current source", "Current source", []string{"history", "source"})+"## Supersedes\n\n[Old](/docs/old.md)\n")
		report, exit := graphCLIRun(t, bin, dir)
		if exit != 0 {
			t.Fatalf("advisories must not create undeclared obligations: exit=%d, report=%+v", exit, report)
		}
		found := map[string]bool{}
		for _, finding := range report.Findings {
			if finding.Code == "orphans" || finding.Code == "superseded_deps" {
				found[finding.Code] = true
				if finding.Blocking {
					t.Errorf("advisory marked blocking: %+v", finding)
				}
			}
		}
		if !found["orphans"] || !found["superseded_deps"] {
			t.Errorf("graph advisory results disappeared: %+v", report.Findings)
		}
	})

	t.Run("fractional cardinalities cannot weaken rules", func(t *testing.T) {
		for _, rule := range []struct{ old, value string }{
			{"min: 1", "min: 1.5"}, {"min: 1", "min: 0.5"}, {"max: 1", "max: -1.5"},
		} {
			t.Run(rule.value, func(t *testing.T) {
				dir := graphCLIFixture(t)
				graphCLIWrite(t, dir, ".okf-profile.yaml", strings.Replace(graphCLIProfile, rule.old, rule.value, 1))
				for _, mode := range []string{"--validate", "--validate-profile"} {
					report, exit := graphCLIRunMode(t, bin, dir, mode)
					if exit != 1 {
						t.Fatalf("%s with %s: exit=%d, findings=%+v", mode, rule.value, exit, report.Findings)
					}
					graphCLIRequireFinding(t, report, "PROFILE_INVALID", "integer")
				}
			})
		}
	})

	t.Run("frontmatter consumes its complete YAML block", func(t *testing.T) {
		for _, trailing := range []string{"invalid: [", "extra: value"} {
			t.Run(trailing, func(t *testing.T) {
				dir := graphCLIFixture(t)
				content := "---\ntype: anchor\ntitle: Anchor\ndescription: The source\ntags: [one, two]\n...\n" + trailing + "\n---\n# Body\n"
				graphCLIWrite(t, dir, "docs/anchor.md", content)
				for _, mode := range []string{"--validate", "--validate-docs", "--validate-graph"} {
					report, exit := graphCLIRunMode(t, bin, dir, mode)
					if exit != 1 {
						t.Fatalf("%s exit=%d, findings=%+v", mode, exit, report.Findings)
					}
					graphCLIRequireFinding(t, report, "E2", "YAML")
				}
			})
		}
	})

	t.Run("reserved metadata belongs to document validation", func(t *testing.T) {
		dir := graphCLIFixture(t)
		graphCLIWrite(t, dir, "docs/log.md", "---\ntype: Log\n...\ninvalid: [\n---\n")
		graphCLIWrite(t, dir, "docs/index.md", "---\ntype: [\n---\n")
		if report, exit := graphCLIRunMode(t, bin, dir, "--validate-graph"); exit != 0 {
			t.Fatalf("reserved metadata should not prevent graph validation: exit=%d report=%+v", exit, report)
		}
		for _, mode := range []string{"--validate", "--validate-docs"} {
			report, exit := graphCLIRunMode(t, bin, dir, mode)
			if exit != 1 {
				t.Fatalf("%s must reject malformed reserved metadata: exit=%d", mode, exit)
			}
			graphCLIRequireFinding(t, report, "E3", "YAML")
		}
	})

	t.Run("clean violation correction", func(t *testing.T) {
		dir := graphCLIFixture(t)
		report, exit := graphCLIRun(t, bin, dir)
		if exit != 0 {
			t.Fatalf("clean corpus exit=%d, findings=%+v", exit, report.Findings)
		}
		if report.Summary.Files != 4 || report.Summary.Documents != 2 || report.Summary.Reserved != 2 {
			t.Errorf("wrong inventory counts: %+v", report.Summary)
		}
		matched := make(map[string]int)
		for _, rule := range report.InvariantMatches {
			matched[rule.ID] = rule.Matched
		}
		if n, ok := matched["requirement-has-source"]; !ok || n != 1 {
			t.Errorf("requirement rule match count=%v, want 1", matched)
		}
		if n, ok := matched["future-record-has-source"]; !ok || n != 0 {
			t.Errorf("unused future type match count=%v, want an explicit 0", matched)
		}

		graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement("No relationship yet.\n"))
		report, exit = graphCLIRun(t, bin, dir)
		if exit != 1 {
			t.Fatalf("missing required edge exit=%d, want 1", exit)
		}
		graphCLIRequireFinding(t, report, "", "expected at least 1")

		// Document-only validation deliberately excludes graph obligations.
		if _, exit := graphCLIRunMode(t, bin, dir, "--validate-docs"); exit != 0 {
			t.Errorf("document-only validation exit=%d, want 0", exit)
		}

		graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement("## Derived from\n\n[Source](/docs/anchor.md)\n"))
		report, exit = graphCLIRun(t, bin, dir)
		if exit != 0 {
			t.Fatalf("corrected corpus exit=%d, findings=%+v", exit, report.Findings)
		}
	})

	tests := []struct {
		name    string
		change  func(*testing.T, string)
		args    []string
		exit    int
		code    string
		message string
	}{
		{
			name: "unknown document type",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, "docs/retry.md", frontmatter("undeclared", "Unknown", "Unknown record", []string{"records", "metadata"}))
			},
			exit: 1, code: "W3", message: "unknown type",
		},
		{
			name: "concept alias is not a canonical type",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, ".okf-profile.yaml", strings.Replace(graphCLIProfile, "  - name: requirement\n", "  - name: requirement\n    aliases: [legacy-requirement]\n", 1))
				graphCLIWrite(t, dir, "docs/retry.md", frontmatter("legacy-requirement", "Alias", "Type alias is metadata", []string{"records", "metadata"}))
			},
			exit: 1, code: "W3", message: "unknown type",
		},
		{
			name: "missing type cannot disappear from validation",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, "docs/omitted.md", "---\ntitle: Missing type\n---\n# Record\n")
			},
			exit: 1, code: "E2", message: "type",
		},
		{
			name:   "missing frontmatter cannot disappear from validation",
			change: func(t *testing.T, dir string) { graphCLIWrite(t, dir, "docs/omitted.md", "# No frontmatter\n") },
			exit:   1, code: "E1", message: "frontmatter",
		},
		{
			name:   "malformed document YAML",
			change: func(t *testing.T, dir string) { graphCLIWrite(t, dir, "docs/omitted.md", "---\ntype: [\n---\n") },
			exit:   1, code: "E2", message: "invalid YAML",
		},
		{
			name: "duplicate document YAML field",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, "docs/omitted.md", "---\ntype: anchor\ntype: requirement\n---\n")
			},
			exit: 1, code: "E2", message: "invalid YAML",
		},
		{
			name: "reserved index still receives conformance validation",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, "docs/index.md", "---\ntype: anchor\n---\n# Index\n")
			},
			exit: 1, code: "E3", message: "must not have frontmatter",
		},
		{
			name: "document warning is blocking",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, "docs/anchor.md", frontmatter("anchor", "", "Missing title", []string{"records", "metadata"}))
			},
			exit: 1, code: "W1", message: "missing title",
		},
		{
			name: "dangling reference",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement("## Derived from\n\n[Missing](/docs/missing.md)\n"))
			},
			exit: 1, message: "does not resolve",
		},
		{
			name: "invalid target even when edge satisfies cardinality",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement("## Derived from\n\n[Wrong target](/docs/retry.md)\n"))
			},
			exit: 1, message: "target type",
		},
		{
			name: "invalid source type",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, "docs/anchor.md", frontmatter("anchor", "Source", "Invalid outgoing relationship", []string{"records", "metadata"})+"## Derived from\n\n[Source](/docs/anchor.md)\n")
			},
			exit: 1, message: "source type",
		},
		{
			name: "maximum cardinality counts extracted edges",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement("## Derived from\n\n[First](/docs/anchor.md)\n[Second](/docs/anchor.md)\n"))
			},
			exit: 1, message: "expected at most 1",
		},
		{
			name: "notification invariant is still required",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, ".okf-profile.yaml", strings.Replace(graphCLIProfile, "severity: warning", "severity: notification", 1))
				graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement("No relationship.\n"))
			},
			exit: 1, message: "expected at least 1",
		},
		{
			name:   "malformed discovered profile has no fallback",
			change: func(t *testing.T, dir string) { graphCLIWrite(t, dir, ".okf-profile.yaml", "version: [\n") },
			exit:   1, message: "profile",
		},
		{
			name: "unsupported enforcement field has no fallback",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, ".okf-profile.yaml", graphCLIProfile+"unsupported_enforcement: true\n")
			},
			exit: 1, message: "unsupported_enforcement",
		},
		{
			name: "undeclared relationship reference",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, ".okf-profile.yaml", strings.ReplaceAll(graphCLIProfile, "relationship: derived-from", "relationship: absent"))
			},
			exit: 1, message: "absent",
		},
		{
			name: "duplicate profile YAML field",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, ".okf-profile.yaml", graphCLIProfile+"version: \"1.0\"\n")
			},
			exit: 1, message: "already defined",
		},
		{
			name: "duplicate relationship name",
			change: func(t *testing.T, dir string) {
				duplicate := "  - name: derived-from\n    heading_aliases: [Another heading]\n"
				graphCLIWrite(t, dir, ".okf-profile.yaml", strings.Replace(graphCLIProfile, "invariants:\n", duplicate+"invariants:\n", 1))
			},
			exit: 1, message: "duplicate",
		},
		{
			name: "required missing profile is incomplete",
			change: func(t *testing.T, dir string) {
				if err := os.Remove(filepath.Join(dir, ".okf-profile.yaml")); err != nil {
					t.Fatal(err)
				}
			},
			args: []string{"--require-profile"}, exit: 2,
		},
		{name: "missing corpus is incomplete", args: []string{"--path", "missing"}, exit: 2},
		{name: "expired deadline is incomplete", args: []string{"--timeout", "1ns"}, exit: 2},
		{name: "modes are mutually exclusive", args: []string{"--validate-graph"}, exit: 2},
		{
			name: "empty concept corpus fails",
			change: func(t *testing.T, dir string) {
				for _, path := range []string{"docs/anchor.md", "docs/retry.md"} {
					if err := os.Remove(filepath.Join(dir, filepath.FromSlash(path))); err != nil {
						t.Fatal(err)
					}
				}
			},
			exit: 1,
		},
		{
			name: "explicit profile takes precedence",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, "config/profile.yaml", graphCLIProfile)
				graphCLIWrite(t, dir, ".okf-profile.yaml", "invalid: [\n")
			},
			args: []string{"--profile", "config/profile.yaml"}, exit: 0,
		},
		{
			name: "types only profile loads without relationship rules",
			change: func(t *testing.T, dir string) {
				graphCLIWrite(t, dir, ".okf-profile.yaml", "version: \"1.0\"\nconcept_types:\n  - name: anchor\n  - name: requirement\n")
			},
			exit: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := graphCLIFixture(t)
			if tt.change != nil {
				tt.change(t, dir)
			}
			report, exit := graphCLIRun(t, bin, dir, tt.args...)
			if exit != tt.exit {
				t.Fatalf("exit=%d, want %d; findings=%+v", exit, tt.exit, report.Findings)
			}
			if tt.message != "" || tt.code != "" {
				graphCLIRequireFinding(t, report, tt.code, tt.message)
			}
			if tt.name == "invalid target even when edge satisfies cardinality" {
				for _, f := range report.Findings {
					if strings.Contains(f.Message, "expected at least") {
						t.Errorf("fixture must satisfy min cardinality while violating endpoint restrictions: %+v", f)
					}
				}
			}
		})
	}

	t.Run("graph-only excludes document quality warnings", func(t *testing.T) {
		dir := graphCLIFixture(t)
		graphCLIWrite(t, dir, "docs/anchor.md", "---\ntype: anchor\n---\n# Source\n")
		report, exit := graphCLIRunMode(t, bin, dir, "--validate-graph")
		if exit != 0 {
			t.Fatalf("graph-only should accept valid graph prerequisites despite missing metadata: exit=%d findings=%+v", exit, report.Findings)
		}
		for _, mode := range []string{"--validate", "--validate-docs"} {
			report, exit = graphCLIRunMode(t, bin, dir, mode)
			if exit != 1 {
				t.Fatalf("%s exit=%d, want 1", mode, exit)
			}
			graphCLIRequireFinding(t, report, "W1", "missing title")
		}
	})

	t.Run("graph-only still rejects malformed and unknown concepts", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			content string
			code    string
		}{
			{name: "missing type", content: "---\ntitle: No type\n---\n", code: "E2"},
			{name: "missing frontmatter", content: "# Missing frontmatter\n", code: "E1"},
			{name: "unknown type", content: "---\ntype: undeclared\n---\n", code: "W3"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := graphCLIFixture(t)
				graphCLIWrite(t, dir, "docs/bad.md", tc.content)
				report, exit := graphCLIRunMode(t, bin, dir, "--validate-graph")
				if exit != 1 {
					t.Fatalf("graph-only exit=%d, want 1", exit)
				}
				graphCLIRequireFinding(t, report, tc.code, "")
			})
		}
	})

	t.Run("profile-only does not validate documents", func(t *testing.T) {
		dir := graphCLIFixture(t)
		graphCLIWrite(t, dir, "docs/bad.md", "# Not a conformant document\n")
		report, exit := graphCLIRunMode(t, bin, dir, "--validate-profile")
		if exit != 0 || report.Summary.Files != 0 {
			t.Errorf("profile-only should not scan documents: exit=%d report=%+v", exit, report)
		}
	})

	t.Run("applicable checks run without an optional profile and disclose skipped rules", func(t *testing.T) {
		dir := graphCLIFixture(t)
		if err := os.Remove(filepath.Join(dir, ".okf-profile.yaml")); err != nil {
			t.Fatal(err)
		}
		for _, mode := range []string{"--validate", "--validate-docs", "--validate-graph"} {
			report, exit := graphCLIRunMode(t, bin, dir, mode)
			if exit != 0 || !report.Complete || report.ProfileLoaded || report.ProfileRequired || report.TypeVocabularyChecked || len(report.ChecksSkipped) == 0 {
				t.Errorf("%s absent-profile contract: exit=%d report=%+v", mode, exit, report)
			}
		}
		graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement("[Missing](/docs/missing.md)\n"))
		for _, mode := range []string{"--validate", "--validate-graph"} {
			report, exit := graphCLIRunMode(t, bin, dir, mode)
			if exit != 1 {
				t.Fatalf("%s must still reject dangling links without a profile: exit=%d report=%+v", mode, exit, report)
			}
			graphCLIRequireFinding(t, report, "dangling", "does not resolve")
		}
	})

	t.Run("document-only uses available canonical vocabulary and rejects invalid profiles", func(t *testing.T) {
		dir := graphCLIFixture(t)
		graphCLIWrite(t, dir, "docs/bad.md", frontmatter("undeclared", "Unknown", "Unknown type", []string{"records", "metadata"}))
		report, exit := graphCLIRunMode(t, bin, dir, "--validate-docs")
		if exit != 1 || !report.TypeVocabularyChecked {
			t.Fatalf("document-only should check available vocabulary: exit=%d report=%+v", exit, report)
		}
		graphCLIRequireFinding(t, report, "W3", "unknown type")
		graphCLIWrite(t, dir, ".okf-profile.yaml", "version: [\n")
		_, exit = graphCLIRunMode(t, bin, dir, "--validate-docs")
		if exit != 1 {
			t.Errorf("invalid discovered profile exit=%d, want 1", exit)
		}
	})

	t.Run("hidden descendants follow explicit scope and VCS stays excluded", func(t *testing.T) {
		dir := graphCLIFixture(t)
		graphCLIWrite(t, dir, "docs/.drafts/bad.md", "# Missing frontmatter\n")
		_, exit := graphCLIRun(t, bin, dir)
		if exit != 0 {
			t.Fatalf("hidden opt-out exit=%d, want 0", exit)
		}
		report, exit := graphCLIRun(t, bin, dir, "--enable-hidden")
		if exit != 1 {
			t.Fatalf("hidden opt-in exit=%d, want 1", exit)
		}
		graphCLIRequireFinding(t, report, "E1", "frontmatter")
		if err := os.RemoveAll(filepath.Join(dir, "docs", ".drafts")); err != nil {
			t.Fatal(err)
		}
		for _, vcs := range []string{".git", ".hg", ".svn"} {
			graphCLIWrite(t, dir, "docs/"+vcs+"/bad.md", "# Not an OKF document\n")
		}
		report, exit = graphCLIRun(t, bin, dir, "--enable-hidden")
		if exit != 0 || report.Summary.Files != 4 {
			t.Errorf("VCS files must not enter validation: exit=%d report=%+v", exit, report)
		}
	})

	t.Run("outside selected corpus is a dangling destination", func(t *testing.T) {
		dir := graphCLIFixture(t)
		graphCLIWrite(t, dir, "other/source.md", frontmatter("anchor", "Other", "Outside the corpus", []string{"records", "metadata"}))
		graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement("## Derived from\n\n[Other](/other/source.md)\n"))
		report, exit := graphCLIRun(t, bin, dir)
		if exit != 1 {
			t.Fatalf("exit=%d, want 1", exit)
		}
		graphCLIRequireFinding(t, report, "", "does not resolve")
	})

	t.Run("scope outside repository is incomplete", func(t *testing.T) {
		dir := graphCLIFixture(t)
		_, exit := graphCLIRun(t, bin, dir, "--path", t.TempDir())
		if exit != 2 {
			t.Errorf("exit=%d, want 2", exit)
		}
	})

	t.Run("symlink cannot hide omitted documentation", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("creating symlinks requires additional privileges on Windows")
		}
		dir := graphCLIFixture(t)
		outside := t.TempDir()
		graphCLIWrite(t, outside, "bad.md", "# Missing frontmatter\n")
		if err := os.Symlink(outside, filepath.Join(dir, "docs", "linked")); err != nil {
			t.Fatal(err)
		}
		_, exit := graphCLIRun(t, bin, dir)
		if exit != 2 {
			t.Errorf("directory symlink exit=%d, want 2", exit)
		}
	})

	t.Run("profile vocabulary and rules evolve without executable changes", func(t *testing.T) {
		dir := graphCLIFixture(t)
		profileText := strings.Replace(graphCLIProfile, "relationships:\n", "  - name: runbook\nrelationships:\n", 1)
		profileText = strings.Replace(profileText, "invariants:\n", "  - name: operates\n    heading_aliases: [Operates]\n    allowed_source_types: [runbook]\n    allowed_target_types: [anchor]\ninvariants:\n", 1)
		profileText += "  - id: runbook-has-source\n    source_type: runbook\n    relationship: operates\n    direction: outgoing\n    min: 1\n    max: -1\n    severity: error\n"
		graphCLIWrite(t, dir, ".okf-profile.yaml", profileText)
		body := frontmatter("runbook", "Recovery", "Recover reliable requests", []string{"operations", "recovery"})
		graphCLIWrite(t, dir, "docs/recovery.md", body)
		report, exit := graphCLIRun(t, bin, dir)
		if exit != 1 {
			t.Fatalf("new required rule exit=%d, want 1", exit)
		}
		graphCLIRequireFinding(t, report, "", "runbook-has-source")
		for _, f := range report.Findings {
			if f.Code == "W3" {
				t.Errorf("new declared type was not recognized: %+v", f)
			}
		}
		graphCLIWrite(t, dir, "docs/recovery.md", body+"## Operates\n\n[Source](/docs/anchor.md)\n")
		report, exit = graphCLIRun(t, bin, dir)
		if exit != 0 || report.Summary.Documents != 3 {
			t.Errorf("new type and corrected invariant must pass: exit=%d report=%+v", exit, report)
		}
	})
}
