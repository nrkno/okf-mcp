package checker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const captureProfile = `name: graph export
version: '1.0'
concept_types:
  - name: note
relationships:
  - name: cites
    inverse: cited_by
    allowed_source_types: [note]
    allowed_target_types: [note]
    heading_aliases: [Cites]
invariants:
  - id: citation-required
    source_type: note
    relationship: cites
    direction: outgoing
    min: 1
    max: -1
    severity: error
`

func TestCaptureGraphPreservesGraphWithoutRequiringValidation(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeInput(t, filepath.Join(root, ".okf-profile.yaml"), captureProfile)
	writeInput(t, filepath.Join(root, "a.md"), adaptiveDoc("note", "\n## Cites\n[B](b.md)\n[Missing](missing.md)\n\n## Resources\n[File](resource.txt)\n"))
	writeInput(t, filepath.Join(root, "b.md"), adaptiveDoc("note", ""))
	writeInput(t, filepath.Join(root, "resource.txt"), "ordinary resource\n")
	writeInput(t, filepath.Join(root, "README.md"), "# Repository guidance\n")
	writeInput(t, filepath.Join(root, "missing-type.md"), "---\ntitle: No concept type\n---\n")
	writeInput(t, filepath.Join(root, "unclosed.md"), "---\ntype: note\n")
	writeInput(t, filepath.Join(root, "index.md"), "# Notes\n")
	writeInput(t, filepath.Join(root, "log.md"), "# Not validated during export\n")

	snapshot, err := CaptureGraph(t.Context(), Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.ProfileLoaded || snapshot.ProfilePath != ".okf-profile.yaml" || snapshot.Scope != "." || len(snapshot.InputSHA256) != 64 {
		t.Fatalf("capture metadata: %+v", snapshot)
	}
	if !slices.Equal(snapshot.Files, []string{"README.md", "a.md", "b.md", "index.md", "log.md", "missing-type.md", "unclosed.md"}) ||
		!slices.Equal(snapshot.Unindexed, []string{"README.md", "missing-type.md", "unclosed.md"}) ||
		!slices.Equal(snapshot.Reserved, []string{"index.md", "log.md"}) {
		t.Fatalf("capture inventories: %+v", snapshot)
	}
	g := snapshot.Graph
	if len(g.Nodes) != 2 || len(g.OutEdges["a.md"]) != 1 || g.OutEdges["a.md"][0].Type != "cites" ||
		len(g.Dangling) != 1 || g.Dangling[0].Target != "missing.md" {
		t.Fatalf("graph lost concept, relationship or dangling reference: %+v", g)
	}
	foundCardinality := false
	for _, finding := range g.Integrity().Findings {
		foundCardinality = foundCardinality || finding.Check == "cardinality_violation"
	}
	if !foundCardinality {
		t.Fatal("fixture must retain a graph that violates its profile invariant")
	}

	again, err := CaptureGraph(t.Context(), Options{Root: root})
	if err != nil || again.InputSHA256 != snapshot.InputSHA256 {
		t.Fatalf("unchanged inputs changed export fingerprint: %+v, %v", again, err)
	}
	writeInput(t, filepath.Join(root, "a.md"), adaptiveDoc("note", ""))
	if len(g.OutEdges["a.md"]) != 1 || len(g.Dangling) != 1 {
		t.Fatal("returned graph changed after its captured source was edited")
	}
}

func TestCaptureGraphProfileFreeScopeAndEmptyGraph(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	docs := filepath.Join(root, "docs")
	if err := os.Mkdir(docs, 0o700); err != nil {
		t.Fatal(err)
	}
	writeInput(t, filepath.Join(docs, "a.md"), adaptiveDoc("future-type", "\n[Local](/docs/b.md)\n[Outside](/outside.md)\n"))
	writeInput(t, filepath.Join(docs, "b.md"), adaptiveDoc("future-type", ""))
	writeInput(t, filepath.Join(root, "outside.md"), adaptiveDoc("future-type", ""))
	snapshot, err := CaptureGraph(t.Context(), Options{Root: root, Path: "docs"})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.ProfileLoaded || snapshot.Scope != "docs" || len(snapshot.Graph.Nodes) != 2 || len(snapshot.Graph.Dangling) != 0 {
		t.Fatalf("profile-free scope: %+v", snapshot)
	}
	edges := snapshot.Graph.OutEdges[filepath.Join("docs", "a.md")]
	if len(edges) != 1 || edges[0].Type != "untyped" || edges[0].Target != filepath.Join("docs", "b.md") {
		t.Fatalf("scoped edges: %+v", edges)
	}
	empty, err := CaptureGraph(t.Context(), Options{Root: t.TempDir()})
	if err != nil || empty == nil || len(empty.Graph.Nodes) != 0 || len(empty.Files) != 0 || empty.Unindexed == nil || empty.Reserved == nil {
		t.Fatalf("empty export: %+v, %v", empty, err)
	}
}

func TestCaptureGraphFailsWithoutReturningPartialGraph(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"malformed document", "invalid profile", "explicit missing profile", "required missing profile", "missing scope", "outside scope", "symlink", "file selection", "known types"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeInput(t, filepath.Join(root, "a.md"), adaptiveDoc("note", ""))
			opts := Options{Root: root}
			switch name {
			case "malformed document":
				writeInput(t, filepath.Join(root, "bad.md"), "---\ntype: [\n---\n")
			case "invalid profile":
				writeInput(t, filepath.Join(root, ".okf-profile.yaml"), "concept_types: [\n")
			case "explicit missing profile":
				opts.Profile = "absent.yaml"
			case "required missing profile":
				opts.RequireProfile = true
			case "missing scope":
				opts.Path = "absent"
			case "outside scope":
				opts.Path = ".."
			case "symlink":
				if err := os.Symlink("a.md", filepath.Join(root, "link.md")); err != nil {
					t.Skipf("symlinks unavailable: %v", err)
				}
			case "file selection":
				opts.FilePath = "a.md"
			case "known types":
				opts.KnownTypes = []string{"note"}
			}
			snapshot, err := CaptureGraph(t.Context(), opts)
			if err == nil || snapshot != nil {
				t.Fatalf("failed capture returned graph: %+v, %v", snapshot, err)
			}
		})
	}
	t.Run("canceled", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		snapshot, err := CaptureGraph(ctx, Options{Root: t.TempDir()})
		if snapshot != nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled capture: %+v, %v", snapshot, err)
		}
	})
}

func TestCaptureGraphDoesNotApplyClosedTypeVocabulary(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeInput(t, filepath.Join(root, ".okf-profile.yaml"), adaptiveProfile)
	writeInput(t, filepath.Join(root, "future.md"), adaptiveDoc("future-type", ""))
	snapshot, err := CaptureGraph(t.Context(), Options{Root: root})
	if err != nil || snapshot == nil {
		t.Fatalf("export suppressed an indexed, unknown-type concept: %+v, %v", snapshot, err)
	}
	if node := snapshot.Graph.Nodes["future.md"]; node == nil || node.Type != "future-type" {
		t.Fatalf("unknown-type concept: %+v", node)
	}
	report := Run(t.Context(), Options{Root: root, Mode: Graph})
	unknownType := false
	for _, finding := range report.Findings {
		unknownType = unknownType || finding.Code == "W3" && strings.Contains(finding.Message, "future-type")
	}
	if report.ExitCode() != 1 || !unknownType {
		t.Fatalf("validation must continue to reject the undeclared type: %+v", report)
	}
}
