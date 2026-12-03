package index

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/profile"
	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

func TestRebuildFromSnapshot_MatchesLiveIndexWithoutDisk(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeRaw(t, dir, "docs/index.md", "# Index\n")
	writeRaw(t, dir, "docs/log.md", "---\ntype: Log\n---\n# Log\n")
	writeRaw(t, dir, "docs/source.md", "---\ntype: Source\ntitle: Source\ndescription: Source\n---\n[Target](/docs/target.md)\n")
	writeDoc(t, dir, "docs/target.md", "Target", "Target", []string{"example"})
	live := New(dir, scanner.ScanOptions{}, profile.Default())
	if err := live.Rebuild(); err != nil {
		t.Fatal(err)
	}
	contents := make(map[string][]byte)
	for _, name := range []string{"index.md", "log.md", "source.md", "target.md"} {
		path := filepath.Join("docs", name)
		data, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatal(err)
		}
		contents[path] = data
	}
	if err := os.RemoveAll(filepath.Join(dir, "docs")); err != nil {
		t.Fatal(err)
	}
	snapshot := New(dir, scanner.ScanOptions{}, profile.Default())
	if err := snapshot.RebuildFromSnapshot(contents); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(snapshot.Docs(), live.Docs()) || !reflect.DeepEqual(snapshot.Reserved(), live.Reserved()) || !reflect.DeepEqual(snapshot.Tree(), live.Tree()) {
		t.Fatalf("snapshot changed index projection: docs=%+v reserved=%+v", snapshot.Docs(), snapshot.Reserved())
	}
	if len(snapshot.Docs()) != 2 || len(snapshot.Reserved()) != 2 || len(snapshot.Graph().Nodes) != 2 {
		t.Fatal("snapshot inventory counts differ")
	}
	if got := snapshot.Graph().OutEdges[filepath.Join("docs", "source.md")]; len(got) != 1 || got[0].Target != filepath.Join("docs", "target.md") {
		t.Fatalf("root-relative links changed: %+v", got)
	}
}

func TestRebuildFromSnapshot_PreservesMissingTypeGateAndSuppliedHiddenFiles(t *testing.T) {
	t.Parallel()
	idx := New(t.TempDir(), scanner.ScanOptions{}, profile.Default())
	contents := map[string][]byte{
		"no-type.md":                       []byte("---\ntitle: No type\n---\n"),
		filepath.Join(".hidden", "doc.md"): []byte("---\ntype: Guide\ntitle: Guide\ndescription: Guide\n---\n"),
	}
	if err := idx.RebuildFromSnapshot(contents); err != nil {
		t.Fatal(err)
	}
	docs := idx.Docs()
	if len(docs) != 1 || docs[0].FilePath != filepath.Join(".hidden", "doc.md") {
		t.Fatalf("unexpected indexed inventory: %+v", docs)
	}
}

func TestRebuildFromSnapshot_RejectsInvalidInputWithoutPartialPublication(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		contents map[string][]byte
		want     string
	}{
		{name: "malformed document", contents: map[string][]byte{"doc.md": []byte("---\ntype: [\n---\n")}, want: "index: parse"},
		{name: "parent path", contents: map[string][]byte{filepath.Join("..", "doc.md"): nil}, want: "invalid snapshot path"},
		{name: "non-Markdown path", contents: map[string][]byte{"doc.txt": nil}, want: "invalid snapshot path"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			idx := New(t.TempDir(), scanner.ScanOptions{}, profile.Default())
			initial := map[string][]byte{"initial.md": []byte("---\ntype: Guide\ntitle: Initial\ndescription: Initial\n---\n")}
			if err := idx.RebuildFromSnapshot(initial); err != nil {
				t.Fatal(err)
			}
			before := idx.Tree()
			if err := idx.RebuildFromSnapshot(tc.contents); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got error %v, want %q", err, tc.want)
			}
			if !reflect.DeepEqual(idx.Tree(), before) || len(idx.Graph().Nodes) != 1 {
				t.Fatal("failed snapshot replaced previously complete index")
			}
		})
	}
}
