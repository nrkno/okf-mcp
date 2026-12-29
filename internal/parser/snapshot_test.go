package parser

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestParseContent_UsesCapturedBytes(t *testing.T) {
	t.Parallel()
	content := "---\ntype: Guide\ntitle: Example\ndescription: Captured input\ntags: [one, two]\n---\n# Body\n"
	path := filepath.Join(t.TempDir(), "absent.md") // never created: the path is only a label
	got, ok, err := ParseContent(path, []byte(content))
	if err != nil || !ok {
		t.Fatalf("ParseContent: ok=%v, err=%v", ok, err)
	}
	want := Doc{
		Type: "Guide", Title: "Example", Description: "Captured input",
		Tags: []string{"one", "two"}, FilePath: path, BodyOffset: len(content) - len("# Body\n"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got=%+v, want=%+v", got, want)
	}
}
