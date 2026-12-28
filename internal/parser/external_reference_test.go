package parser

import (
	"slices"
	"strings"
	"testing"
)

func TestExternalReferenceDeclarations(t *testing.T) {
	t.Parallel()
	got, err := ParseMetadata(`type: guide
owner_extension: {anything: true}
external_refs:
  - {relation: verified_by, path: tests/check.py, symbol: Suite.test_method}
  - {relation: implemented_by, path: "src/example file.go"}
`)
	want := []ExternalReference{
		{Relation: "verified_by", Path: "tests/check.py", Symbol: "Suite.test_method", FileLine: 5},
		{Relation: "implemented_by", Path: "src/example file.go", FileLine: 6},
	}
	if err != nil || !slices.Equal(got.ExternalRefs, want) {
		t.Fatalf("external_refs=%+v, err=%v", got.ExternalRefs, err)
	}
	for _, fields := range []string{"", "external_refs: []"} {
		if got, err := ParseMetadata("type: guide\n" + fields); err != nil || len(got.ExternalRefs) != 0 {
			t.Errorf("optional declarations: %+v, %v", got, err)
		}
	}
}

func TestExternalReferenceRejectsInvalidMetadata(t *testing.T) {
	t.Parallel()
	for _, field := range []string{
		"null", "{}", "foo", "[{}]", "[null]", "[{path: a.go}]", "[{relation: refers}]",
		"[{relation: refs, path: a.go, status: passed}]", "[{relation: refs, path: a.go, path: b.go}]",
		"[{relation: refs, path: a.go}, {path: a.go, relation: refs}]",
		"[{relation: REF, path: a.go}]", "[{relation: 123, path: a.go}]",
		"[{relation: references, path: ../a.go}]", "[{relation: related, path: /etc/config}]",
		"[{relation: related, path: ./src/a.go}]", "[{relation: related, path: src//a.go}]",
		"[{relation: related, path: 'C:/a.go'}]", `[{relation: related, path: 'src\a.go'}]`,
		"[{relation: related, path: 'https://example.com'}]", "[{relation: refs, path: a.go, symbol: null}]",
		"[{relation: refs, path: a.go, symbol: ' '}]", "[{relation: refs, path: a.go, symbol: true}]",
	} {
		t.Run(field, func(t *testing.T) {
			_, err := ParseMetadata("type: guide\nexternal_refs: " + field)
			if err == nil || !strings.Contains(err.Error(), "external_refs") {
				t.Fatalf("expected external_refs diagnostic, got %v", err)
			}
		})
	}
}
