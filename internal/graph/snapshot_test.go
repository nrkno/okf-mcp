package graph

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/parser"
	"github.com/nrkno/plattform-okf-mcp/internal/profile"
)

func TestBuildSnapshot_MatchesLiveProjectionWithoutDisk(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	prof := loadProfile(t, dir, `version: "1.0"
relationships:
  - name: references
    heading_aliases: [References]
    inverse: referenced-by
    allowed_source_types: [Source]
    allowed_target_types: [Target]
invariants:
  - id: reference-required
    source_type: Source
    relationship: references
    direction: outgoing
    min: 1
    max: 1
    severity: warning
`)
	source := writeDoc(t, dir, "docs/source.md", "type: Source\ntitle: Source\n", "## References\n[Target](/docs/target.md)\n[Missing](missing.md)\n")
	target := writeDoc(t, dir, "docs/target.md", "type: Target\ntitle: Target\n", "# Target\n")
	docs := []parser.Doc{parseFixture(t, dir, source), parseFixture(t, dir, target)}
	want := Build(docs, dir, prof)
	contents := make(map[string][]byte)
	for _, doc := range docs {
		path := filepath.Join(dir, doc.FilePath)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		contents[doc.FilePath] = data
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	// Input order must not change the snapshot projection (I-21).
	docs[0], docs[1] = docs[1], docs[0]
	got, err := BuildSnapshot(docs, dir, prof, contents)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("snapshot graph differs from live graph: got=%+v, want=%+v", got, want)
	}
	if len(got.OutEdges[source]) != 1 || len(got.InEdges[target]) != 1 || len(got.Dangling) != 1 {
		t.Fatalf("expected typed forward/inverse edge and dangling reference: %+v", got)
	}
	if !reflect.DeepEqual(got.Integrity(), want.Integrity()) {
		t.Fatal("snapshot integrity differs from live integrity")
	}
}

func TestBuildSnapshot_RejectsIncompleteContents(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		offset   int
		contents map[string][]byte
		want     string
	}{
		{name: "missing document", contents: map[string][]byte{}, want: "snapshot is missing"},
		{name: "negative body offset", offset: -1, contents: map[string][]byte{"doc.md": []byte("body")}, want: "invalid body offset"},
		{name: "body offset past end", offset: 5, contents: map[string][]byte{"doc.md": []byte("body")}, want: "invalid body offset"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			docs := []parser.Doc{{FilePath: "doc.md", Type: "Guide", BodyOffset: tc.offset}}
			got, err := BuildSnapshot(docs, t.TempDir(), profile.Default(), tc.contents)
			if err == nil || !strings.Contains(err.Error(), tc.want) || got != nil {
				t.Fatalf("graph=%+v, err=%v; want %q and no partial graph", got, err, tc.want)
			}
		})
	}
}
