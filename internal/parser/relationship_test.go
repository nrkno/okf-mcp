package parser

import (
	"slices"
	"testing"
)

func TestRelationshipDeclarations(t *testing.T) {
	t.Parallel()
	got, err := ParseMetadata("type: guide\nrelationships:\n  stories:\n    - docs/story.md\n    - docs/more stories.md\n  related: docs/indexed.md\n")
	want := []Relationship{
		{Key: "stories", Target: "docs/story.md", FileLine: 5},
		{Key: "stories", Target: "docs/more stories.md", FileLine: 6},
		{Key: "related", Target: "docs/indexed.md", FileLine: 7},
	}
	if err != nil || !slices.Equal(got.Relationships, want) {
		t.Fatalf("relationships=%+v, err=%v", got.Relationships, err)
	}
	for _, invalid := range []string{
		"[]", "null", "{'': a.md}", "{true: a.md}", "{a: 123}", "{a: null}",
		"{a: [a.md, a.md]}", "{a: a.md, a: b.md}", "{a: {target: x.md}}",
		"{a: &link x.md, b: *link}", "{a: ../x.md}", "{a: ./x.md}", "{a: /x.md}",
		"{a: 'docs\\a.md'}", "{a: 'x.md#section'}", "{a: 'https://example.org/'}",
	} {
		if _, err := ParseMetadata("type: guide\nrelationships: " + invalid); err == nil {
			t.Errorf("accepted %q", invalid)
		}
	}
	if _, indexed, err := ParseContent("other.md", []byte("---\nrelationships: foreign\n---\n")); indexed || err != nil {
		t.Fatalf("interpreted foreign metadata: %t, %v", indexed, err)
	}
}
