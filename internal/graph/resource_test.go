package graph

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/parser"
	"github.com/nrkno/plattform-okf-mcp/internal/profile"
)

func TestBuildNavigationDoesNotSatisfySemanticRelationships(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body                  string
		edges, dangling, violations int
	}{
		{
			name:  "concept fragment and ordinary resources",
			body:  "## References\n[Target](target.md#acceptance)\n## Usage\n[Action](../action.yml)\n[Index](index.md)\n[Directory](.)\n[Outside selection](../other.md)\n",
			edges: 1,
		},
		{
			name:  "missing ordinary resource remains dangling",
			body:  "## References\n[Target](target.md)\n## Usage\n[Missing](../missing.yml)\n",
			edges: 1, dangling: 1,
		},
		{
			name:     "existing resource is not a semantic target",
			body:     "## References\n[Action](../action.yml)\n",
			dangling: 1, violations: 1,
		},
		{
			name:     "reserved file is not a semantic target",
			body:     "## References\n[Index](index.md#contents)\n",
			dangling: 1, violations: 1,
		},
		{
			name:     "out of selection concept is not a semantic target",
			body:     "## References\n[Outside selection](../other.md)\n",
			dangling: 1, violations: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			prof := loadProfile(t, dir, `version: "1.0"
relationships:
  - name: references
    heading_aliases: [References]
    allowed_source_types: [Source]
    allowed_target_types: [Target]
invariants:
  - id: source-requires-target
    source_type: Source
    relationship: references
    direction: outgoing
    min: 1
    max: 1
    severity: error
`)
			source := writeDoc(t, dir, "docs/source.md", "type: Source\n", tc.body)
			target := writeDoc(t, dir, "docs/target.md", "type: Target\n", "# Target\n")
			for path, data := range map[string]string{"action.yml": "name: Action\n", "docs/index.md": "# Index\n", "other.md": "---\ntype: Target\n---\n"} {
				if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(path)), []byte(data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			g := Build([]parser.Doc{parseFixture(t, dir, source), parseFixture(t, dir, target)}, dir, prof)
			if len(g.Nodes) != 2 || len(g.OutEdges[source]) != tc.edges || len(g.Dangling) != tc.dangling {
				t.Fatalf("nodes=%d edges=%+v dangling=%+v", len(g.Nodes), g.OutEdges[source], g.Dangling)
			}
			violations := 0
			for _, finding := range g.Integrity().Findings {
				if finding.Check == "cardinality_violation" {
					violations++
				}
			}
			if violations != tc.violations {
				t.Fatalf("cardinality violations=%d, want %d; resource links must not supply concept relationships", violations, tc.violations)
			}
		})
	}
}

func TestBuildSnapshotResourcesAreExplicitAndCancelable(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	contents := map[string][]byte{
		"doc.md":   []byte("[Reserved](index.md)\n[Resource](action.yml)\n"),
		"index.md": []byte("# Index\n"),
	}
	if err := os.WriteFile(filepath.Join(dir, "action.yml"), []byte("exists on disk"), 0o600); err != nil {
		t.Fatal(err)
	}
	docs := []parser.Doc{{FilePath: "doc.md", Type: "Guide"}}
	g, err := BuildSnapshot(docs, dir, profile.Default(), contents)
	if err != nil || len(g.Dangling) != 1 || g.Dangling[0].Target != "action.yml" {
		t.Fatalf("snapshot must use only supplied paths: graph=%+v err=%v", g, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	g, err = BuildSnapshotContext(ctx, docs, dir, profile.Default(), contents, func(string) (bool, error) {
		cancel()
		return true, nil
	})
	if !errors.Is(err, context.Canceled) || g != nil {
		t.Fatalf("cancellation during resource lookup published a graph: %+v, %v", g, err)
	}
	wantErr := errors.New("resource read denied")
	g, err = BuildSnapshotContext(context.Background(), docs, dir, profile.Default(), contents, func(string) (bool, error) {
		return false, wantErr
	})
	if !errors.Is(err, wantErr) || g != nil {
		t.Fatalf("resource error was ignored: %+v, %v", g, err)
	}
}

// A document can become an outside link between parsing and graph construction.
func TestBuildIgnoresBodyReplacedByOutsideLink(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	const head = "---\ntype: Guide\ntitle: T\ndescription: D\n---\n"
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(head+body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, b := filepath.Join(dir, "a.md"), filepath.Join(dir, "b.md")
	write(a, "Body\n")
	write(b, "Body\n")
	write(filepath.Join(outside, "a.md"), "[B](b.md) [Secret](secret-name.md)\n")
	docs := []parser.Doc{parseFixture(t, dir, "a.md"), parseFixture(t, dir, "b.md")}
	if err := os.Remove(a); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "a.md"), a); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	g := Build(docs, dir, profile.Default())
	if len(g.OutEdges["a.md"]) != 0 || len(g.Dangling) != 0 {
		t.Fatalf("outside body reached the graph: edges=%v dangling=%v", g.OutEdges, g.Dangling)
	}
}
