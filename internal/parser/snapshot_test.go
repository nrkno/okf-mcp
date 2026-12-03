package parser

import (
	"os"
	"reflect"
	"testing"
)

func TestParseContent_UsesCapturedBytes(t *testing.T) {
	t.Parallel()
	content := "---\ntype: Guide\ntitle: Example\ndescription: Captured input\ntags: [one, two]\n---\n# Body\n"
	path := writeFile(t, t.TempDir(), "doc.md", content)
	want, ok, err := Parse(path)
	if err != nil || !ok {
		t.Fatalf("Parse: ok=%v, err=%v", ok, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	got, ok, err := ParseContent(path, []byte(content))
	if err != nil || !ok {
		t.Fatalf("ParseContent: ok=%v, err=%v", ok, err)
	}
	if !reflect.DeepEqual(got, want) || content[got.BodyOffset:] != "# Body\n" {
		t.Fatalf("snapshot parse differs: got=%+v, want=%+v", got, want)
	}
}
