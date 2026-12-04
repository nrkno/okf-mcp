package graph

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/parser"
	"github.com/nrkno/plattform-okf-mcp/internal/profile"
)

func TestIntegrityUntypedReferences(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	prof := loadProfile(t, dir, `version: "1.0"
relationships:
  - name: references
    heading_aliases: [References]
    allowed_source_types: [Source]
    allowed_target_types: [Target]
`)
	body := "[Before headings](target.md)\n## Notes\n[First](target.md)\n[Repeated](target.md)\n[External](https://example.invalid)\n[Resource](artifact.txt)\n[Index](index.md)\n[Fragment](#notes)\n## References\n[Typed](target.md)\n[Missing](missing.md)\n"
	source := writeDoc(t, dir, "source.md", "type: Source\ntitle: Source\ndescription: Links under several headings\n", body)
	target := writeDoc(t, dir, "target.md", "type: Target\ntitle: Target\ndescription: Linked concept\n", "# Target\n")
	for name, content := range map[string]string{"artifact.txt": "ordinary resource", "index.md": "# Index\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	g := Build([]parser.Doc{parseFixture(t, dir, source), parseFixture(t, dir, target)}, dir, prof)
	before := append([]Edge(nil), g.OutEdges[source]...)
	result := g.Integrity()
	var untyped []IntegrityFinding
	for _, finding := range result.Findings {
		if finding.Check == "untyped_references" {
			untyped = append(untyped, finding)
		}
	}
	if len(untyped) != 3 {
		t.Fatalf("untyped warnings = %d, want each of 3 authored occurrences: %+v", len(untyped), result.Findings)
	}
	wantLines := []int{1, 3, 4}
	for i, finding := range untyped {
		if finding.Severity != "warning" || finding.Source != source || finding.Target != target || finding.BodyLine != wantLines[i] {
			t.Errorf("untyped warning %d lost authored provenance or warning severity: %+v", i, finding)
		}
	}
	if untyped[0].Heading != "" || untyped[1].Heading != "Notes" || untyped[2].Heading != "Notes" {
		t.Fatalf("untyped warnings lost heading context: %+v", untyped)
	}
	if !reflect.DeepEqual(before, g.OutEdges[source]) || len(g.OutEdges[source]) != 4 || len(g.InEdges[target]) != 4 || len(g.Dangling) != 1 {
		t.Fatalf("diagnostics changed graph facts or ordinary links became graph edges: %+v", g)
	}
	if want := (IntegritySummary{DanglingRefs: 1, UntypedRefs: 3, TotalFindings: 4}); result.Summary != want {
		t.Errorf("summary = %+v, want %+v", result.Summary, want)
	}
	for _, finding := range result.Findings {
		if finding.Check == "dangling" && (finding.BodyLine != 11 || finding.Heading != "References" || finding.Target != "missing.md") {
			t.Errorf("dangling warning lost authored provenance: %+v", finding)
		}
	}
}

func TestIntegrityUntypedProfilePresence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, yaml string
		loaded     bool
	}{
		{name: "nil profile"},
		{name: "default profile"},
		{name: "loaded empty profile", yaml: "version: \"1.0\"\n", loaded: true},
		{name: "loaded concept-only profile", yaml: "version: \"1.0\"\nconcept_types:\n  - name: Note\n", loaded: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			var prof *profile.Profile
			if tc.loaded {
				prof = loadProfile(t, dir, tc.yaml)
			} else if tc.name == "default profile" {
				prof = profile.Default()
			}
			source := writeDoc(t, dir, "source.md", "type: Note\ntitle: Source\ndescription: Links without headings\n", "[Target](target.md)\n[Missing](missing.md)\n")
			target := writeDoc(t, dir, "target.md", "type: Note\ntitle: Target\ndescription: Linked concept\n", "# Target\n")
			g := Build([]parser.Doc{parseFixture(t, dir, source), parseFixture(t, dir, target)}, dir, prof)
			result := g.Integrity()
			untyped := 0
			for _, finding := range result.Findings {
				if finding.Check == "untyped_references" {
					untyped++
				}
				if finding.Check == "dangling" && finding.BodyLine != 2 {
					t.Errorf("dangling body line = %d, want 2", finding.BodyLine)
				}
			}
			want := 0
			if tc.loaded {
				want = 1
			}
			if result.ProfileLoaded != tc.loaded || untyped != want || result.Summary.UntypedRefs != want || result.Summary.DanglingRefs != 1 {
				t.Fatalf("profile presence must control only typed diagnostics: result=%+v", result)
			}
		})
	}
}
