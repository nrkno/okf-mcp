package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

const referenceValidationProfile = `name: reference-checks
version: "1.0"
concept_types:
  - name: guide
relationships:
  - name: related
    heading_aliases: [Related]
    inverse: related-by
    allowed_source_types: [guide]
    allowed_target_types: [guide]
`

// Keep repeated occurrences and headingless links: neither should disappear
// through deduplication, and inverse graph edges must not create extra warnings.
const referenceValidationBody = `[Headingless](/docs/target.md)

## Reading

[First](/docs/target.md)
[Repeated](/docs/target.md)

## Navigation

[Resource](/docs/asset.txt)
[Index](/docs/index.md)
[External](https://example.com)

## Related

[Typed](/docs/target.md)
`

type referenceLocation struct {
	Source   string
	Target   string
	Heading  string
	BodyLine int
}

var referenceUntypedLocations = []referenceLocation{
	{Source: "docs/source.md", Target: "docs/target.md", BodyLine: 1},
	{Source: "docs/source.md", Target: "docs/target.md", Heading: "Reading", BodyLine: 5},
	{Source: "docs/source.md", Target: "docs/target.md", Heading: "Reading", BodyLine: 6},
}

func referenceValidationFixture(t *testing.T, profileYAML, body string) string {
	t.Helper()
	dir := t.TempDir()
	if profileYAML != "" {
		graphCLIWrite(t, dir, ".okf-profile.yaml", profileYAML)
	}
	graphCLIWrite(t, dir, "docs/index.md", "# Documentation\n")
	graphCLIWrite(t, dir, "docs/asset.txt", "An ordinary resource.\n")
	graphCLIWrite(t, dir, "docs/target.md", frontmatter("guide", "Reference target", "A reference target", []string{"docs", "references"}))
	graphCLIWrite(t, dir, "docs/source.md", referenceValidationDocument(body))
	return dir
}

func referenceValidationDocument(body string) string {
	return frontmatter("guide", "Reference source", "A reference source", []string{"docs", "references"}) + body
}

func requireReferenceFindings(t *testing.T, report graphCLIReport, code string, blocking bool, want []referenceLocation) {
	t.Helper()
	var got []referenceLocation
	for _, f := range report.Findings {
		if f.Code != code {
			continue
		}
		if f.Severity != "warning" || f.Blocking != blocking {
			t.Errorf("%s severity=%q blocking=%v, want warning blocking=%v", code, f.Severity, f.Blocking, blocking)
		}
		if f.Line != 0 || f.BodyLine <= 0 {
			t.Errorf("graph finding must use body_line without mislabelling it as document line: %+v", f)
		}
		got = append(got, referenceLocation{Source: f.File, Target: f.Target, Heading: f.Heading, BodyLine: f.BodyLine})
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s locations = %+v, want %+v; report: %+v", code, got, want, report)
	}
}

func TestCLIReferenceValidation(t *testing.T) {
	bin := buildBinary(t)

	t.Run("untyped occurrences are actionable advisories", func(t *testing.T) {
		dir := referenceValidationFixture(t, referenceValidationProfile, referenceValidationBody)
		for _, mode := range []string{"--validate", "--validate-graph"} {
			t.Run(mode, func(t *testing.T) {
				report, exit := graphCLIRunMode(t, bin, dir, mode)
				if exit != 0 || !report.ProfileLoaded || report.Summary.Warnings != 3 || report.Summary.Blocking != 0 {
					t.Fatalf("advisory validation exit=%d: %+v", exit, report)
				}
				requireReferenceFindings(t, report, "untyped_references", false, referenceUntypedLocations)
			})
		}
		out, diagnostic, exit := renderCLIRun(t, bin, dir, "--validate-graph", "--path", "docs")
		if exit != 0 || out != "" {
			t.Fatalf("text validation exit=%d stdout=%q stderr=%s", exit, out, diagnostic)
		}
		for _, want := range []string{"[untyped_references]", "advisory", "docs/source.md", "docs/target.md", "Reading", "(body line 1)", "(body line 5)", "(body line 6)"} {
			if !strings.Contains(diagnostic, want) {
				t.Errorf("text diagnostics omit %q: %s", want, diagnostic)
			}
		}
	})

	t.Run("profile and concern boundaries", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			profile string
			mode    string
			want    []referenceLocation
		}{
			{name: "no profile all", mode: "--validate"},
			{name: "no profile graph", mode: "--validate-graph"},
			{name: "documents only", profile: referenceValidationProfile, mode: "--validate-docs"},
			{name: "profile only", profile: referenceValidationProfile, mode: "--validate-profile"},
			{name: "concept vocabulary is a defined profile", profile: "version: \"1.0\"\nconcept_types:\n  - name: guide\n", mode: "--validate-graph", want: []referenceLocation{{Source: "docs/source.md", Target: "docs/target.md", BodyLine: 1}}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := referenceValidationFixture(t, tc.profile, "[Target](/docs/target.md)\n")
				report, exit := graphCLIRunMode(t, bin, dir, tc.mode)
				if exit != 0 {
					t.Fatalf("advisory boundary exit=%d: %+v", exit, report)
				}
				requireReferenceFindings(t, report, "untyped_references", false, tc.want)
			})
		}
	})

	t.Run("dangling findings match the rendered capture and remain blocking", func(t *testing.T) {
		for _, profileYAML := range []string{referenceValidationProfile, ""} {
			name := "with profile"
			if profileYAML == "" {
				name = "without profile"
			}
			t.Run(name, func(t *testing.T) {
				dir := referenceValidationFixture(t, profileYAML, "## Related\n\n[Target](/docs/target.md)\n[Missing](/docs/missing.md)\n")
				out, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format", "json", "--path", "docs")
				if exit != 0 {
					t.Fatalf("non-enforcing render exit=%d: %s", exit, diagnostic)
				}
				export := renderCLIRead(t, out)
				if len(export.Dangling) != 1 {
					t.Fatalf("render dangling=%+v, want one authored missing reference", export.Dangling)
				}
				dangling := export.Dangling[0]
				want := []referenceLocation{{Source: dangling.Source, Target: dangling.Target, Heading: dangling.Heading, BodyLine: dangling.Line}}
				if dangling.Source != "docs/source.md" || dangling.Target != "/docs/missing.md" || dangling.Heading != "Related" || dangling.Line != 4 {
					t.Fatalf("unexpected captured occurrence: %+v", dangling)
				}
				for _, mode := range []string{"--validate", "--validate-graph"} {
					report, exit := graphCLIRunMode(t, bin, dir, mode)
					if exit != 1 || report.Summary.Blocking != 1 {
						t.Fatalf("%s dangling validation exit=%d: %+v", mode, exit, report)
					}
					requireReferenceFindings(t, report, "dangling", true, want)
				}
			})
		}
	})

	t.Run("typed correction clears the warning", func(t *testing.T) {
		dir := referenceValidationFixture(t, referenceValidationProfile, "## Reading\n\n[Target](/docs/target.md)\n")
		before, _ := graphCLIRun(t, bin, dir)
		requireReferenceFindings(t, before, "untyped_references", false, []referenceLocation{{Source: "docs/source.md", Target: "docs/target.md", Heading: "Reading", BodyLine: 3}})
		graphCLIWrite(t, dir, "docs/source.md", referenceValidationDocument("## Related\n\n[Target](/docs/target.md)\n"))
		after, exit := graphCLIRun(t, bin, dir)
		if exit != 0 || after.Summary.Warnings != 0 {
			t.Fatalf("corrected validation exit=%d: %+v", exit, after)
		}
		requireReferenceFindings(t, after, "untyped_references", false, nil)
	})
}

func TestMCPReferenceValidation(t *testing.T) {
	t.Run("validation scopes and profile reload", func(t *testing.T) {
		dir := referenceValidationFixture(t, referenceValidationProfile, referenceValidationBody)
		srv := newFixtureServer(t, dir, scanner.ScanOptions{})
		defer srv.Close()
		for _, typ := range []string{"", "all", "graph", "doc", "docs", "profile"} {
			args := map[string]any{"path": "docs"}
			if typ != "" {
				args["type"] = typ
			}
			report := mcpValidate(t, srv, args, "passed")
			var want []referenceLocation
			if typ == "" || typ == "all" || typ == "graph" {
				want = referenceUntypedLocations
			}
			requireReferenceFindings(t, report.graphCLIReport, "untyped_references", false, want)
		}
		graphCLIWrite(t, dir, ".okf-profile.yaml", strings.Replace(referenceValidationProfile, "[Related]", "[Related, Reading]", 1))
		reloaded := mcpValidate(t, srv, map[string]any{"path": "docs"}, "passed")
		requireReferenceFindings(t, reloaded.graphCLIReport, "untyped_references", false, referenceUntypedLocations[:1])
		graphCLIWrite(t, dir, "docs/source.md", referenceValidationDocument("## Related\n\n[Target](/docs/target.md)\n"))
		corrected := mcpValidate(t, srv, map[string]any{"path": "docs"}, "passed")
		if corrected.Summary.Warnings != 0 {
			t.Fatalf("corrected documents retain warnings: %+v", corrected)
		}
		if err := os.Remove(filepath.Join(dir, ".okf-profile.yaml")); err != nil {
			t.Fatal(err)
		}
		withoutProfile := mcpValidate(t, srv, map[string]any{"path": "docs"}, "passed")
		requireReferenceFindings(t, withoutProfile.graphCLIReport, "untyped_references", false, nil)
		mcpRequireProfileWarning(t, withoutProfile, true)
	})

	t.Run("dangling remains an MCP validation failure", func(t *testing.T) {
		for _, profileYAML := range []string{referenceValidationProfile, ""} {
			dir := referenceValidationFixture(t, profileYAML, "## Related\n\n[Target](/docs/target.md)\n[Missing](/docs/missing.md)\n")
			srv := newFixtureServer(t, dir, scanner.ScanOptions{})
			for _, typ := range []string{"all", "graph"} {
				report := mcpValidate(t, srv, map[string]any{"path": "docs", "type": typ}, "violations")
				requireReferenceFindings(t, report.graphCLIReport, "dangling", true, []referenceLocation{{Source: "docs/source.md", Target: "/docs/missing.md", Heading: "Related", BodyLine: 4}})
			}
			srv.Close()
		}
	})
}

type referenceIntegrityReport struct {
	ProfileLoaded bool `json:"profile_loaded"`
	Findings      []struct {
		Check    string `json:"check"`
		Severity string `json:"severity"`
		Source   string `json:"source"`
		Target   string `json:"target"`
		Heading  string `json:"heading"`
		BodyLine int    `json:"body_line"`
	} `json:"findings"`
	Summary struct {
		DanglingRefs  int `json:"dangling_refs"`
		UntypedRefs   int `json:"untyped_refs"`
		TotalFindings int `json:"total_findings"`
	} `json:"summary"`
}

func TestMCPReferenceIntegrity(t *testing.T) {
	t.Run("filtered counts and occurrence provenance", func(t *testing.T) {
		dir := referenceValidationFixture(t, referenceValidationProfile, referenceValidationBody+"\n## Related\n\n[Missing](/docs/missing.md)\n")
		srv := newFixtureServer(t, dir, scanner.ScanOptions{})
		defer srv.Close()
		for _, tc := range []struct {
			name     string
			checks   []string
			untyped  int
			dangling int
		}{
			{name: "default", untyped: 3, dangling: 1},
			{name: "untyped only", checks: []string{"untyped_references"}, untyped: 3},
			{name: "dangling only", checks: []string{"dangling"}, dangling: 1},
			{name: "both", checks: []string{"untyped_references", "dangling"}, untyped: 3, dangling: 1},
			{name: "profile violations only", checks: []string{"profile_violations"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				args := map[string]any{}
				if tc.checks != nil {
					args["checks"] = tc.checks
				}
				var report referenceIntegrityReport
				unmarshalText(t, callTool(t, srv, "graph_integrity", args), &report)
				if !report.ProfileLoaded || report.Summary.UntypedRefs != tc.untyped || report.Summary.DanglingRefs != tc.dangling || report.Summary.TotalFindings != tc.untyped+tc.dangling || len(report.Findings) != report.Summary.TotalFindings {
					t.Fatalf("incoherent filtered summary: %+v", report)
				}
				var untyped []referenceLocation
				for _, f := range report.Findings {
					if f.Severity != "warning" || f.BodyLine <= 0 {
						t.Errorf("missing warning severity or occurrence location: %+v", f)
					}
					if f.Check == "untyped_references" {
						untyped = append(untyped, referenceLocation{Source: f.Source, Target: f.Target, Heading: f.Heading, BodyLine: f.BodyLine})
					}
				}
				var want []referenceLocation
				if tc.untyped > 0 {
					want = referenceUntypedLocations
				}
				if !reflect.DeepEqual(untyped, want) {
					t.Errorf("untyped graph provenance=%+v, want %+v", untyped, want)
				}
			})
		}
	})

	t.Run("defined concept vocabulary and absent profile differ", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			profile string
			loaded  bool
			count   int
		}{
			{name: "concept vocabulary", profile: "version: \"1.0\"\nconcept_types:\n  - name: guide\n", loaded: true, count: 1},
			{name: "absent profile"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := referenceValidationFixture(t, tc.profile, "[Target](/docs/target.md)\n")
				srv := newFixtureServer(t, dir, scanner.ScanOptions{})
				defer srv.Close()
				var report referenceIntegrityReport
				unmarshalText(t, callTool(t, srv, "graph_integrity", map[string]any{"checks": []string{"untyped_references"}}), &report)
				if report.ProfileLoaded != tc.loaded || report.Summary.UntypedRefs != tc.count || len(report.Findings) != tc.count || report.Summary.TotalFindings != tc.count {
					t.Fatalf("wrong profile-aware integrity result: %+v", report)
				}
			})
		}
	})
}
