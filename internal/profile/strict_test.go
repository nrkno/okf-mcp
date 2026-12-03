package profile

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const strictProfile = `version: "1.0"
concept_types:
  - name: Source
  - name: Target
    aliases: [Alternative]
relationships:
  - name: references
    heading_aliases: [References]
    inverse: referenced-by
    allowed_source_types: [Source]
    allowed_target_types: [Target]
invariants:
  - id: source-has-target
    source_type: Source
    relationship: references
    direction: outgoing
    min: 1
    max: -1
    severity: warning
`

func TestParseStrict_ValidProfile(t *testing.T) {
	t.Parallel()
	p, err := ParseStrict([]byte(strictProfile))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.ConceptTypes) != 2 || len(p.Relationships) != 1 || len(p.Invariants) != 1 {
		t.Fatalf("unexpected profile contents: %+v", p)
	}
	if rel, ok := p.ClassifyHeading(" REFERENCES "); !ok || rel != "references" {
		t.Errorf("heading classification = (%q, %v)", rel, ok)
	}
	if !p.IsAllowedTarget("references", "Target") || p.IsAllowedTarget("references", "Alternative") {
		t.Error("strict loading must retain canonical-only endpoint matching")
	}
	if aliases := p.ConceptTypeAliases("Target"); len(aliases) != 1 || aliases[0] != "Alternative" {
		t.Errorf("concept aliases were not retained: %v", aliases)
	}
	if p.Invariants[0].Severity != "warning" || p.Invariants[0].Max != -1 {
		t.Errorf("rule values changed: %+v", p.Invariants[0])
	}
}

func TestParseStrict_RejectsUnsupportedProfiles(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		old  string
		new  string
		want string
	}{
		{name: "unknown top-level field", old: "version: \"1.0\"", new: "version: \"1.0\"\nrequired_checks: [anything]", want: "field required_checks not found"},
		{name: "unknown concept field", old: "  - name: Source", new: "  - name: Source\n    required: true", want: "field required not found"},
		{name: "unknown relationship field", old: "    inverse: referenced-by", new: "    inverse: referenced-by\n    required_targets: 1", want: "field required_targets not found"},
		{name: "unsupported invariant condition", old: "    source_type: Source", new: "    source_type: Source\n    when: accepted", want: "field when not found"},
		{name: "duplicate YAML key", old: "version: \"1.0\"", new: "version: \"1.0\"\nversion: \"1.0\"", want: "already defined"},
		{name: "duplicate nested YAML key", old: "    min: 1", new: "    min: 1\n    min: 0", want: "already defined"},
		{name: "duplicate concept", old: "  - name: Target", new: "  - name: Source", want: "duplicate concept name"},
		{name: "empty concept", old: "  - name: Source", new: "  - name: ''", want: "concept name"},
		{name: "blank concept", old: "  - name: Source", new: "  - name: '   '", want: "concept name"},
		{name: "untrimmed concept", old: "  - name: Source", new: "  - name: ' Source '", want: "concept name"},
		{name: "wildcard concept", old: "  - name: Source", new: "  - name: '*'", want: "concept name"},
		{name: "duplicate normalized relationship", old: "invariants:", new: "  - name: ' references '\n    heading_aliases: [Also references]\ninvariants:", want: "duplicate relationship name"},
		{name: "reserved relationship", old: "references", new: "untyped", want: "reserved for unclassified links"},
		{name: "undeclared source endpoint", old: "allowed_source_types: [Source]", new: "allowed_source_types: [Missing]", want: "undeclared allowed_source_types"},
		{name: "undeclared target endpoint", old: "allowed_target_types: [Target]", new: "allowed_target_types: [Missing]", want: "undeclared allowed_target_types"},
		{name: "alias is not canonical type", old: "allowed_target_types: [Target]", new: "allowed_target_types: [Alternative]", want: "undeclared allowed_target_types"},
		{name: "wildcard does not hide undeclared type", old: "allowed_target_types: [Target]", new: "allowed_target_types: ['*', Missing]", want: "undeclared allowed_target_types"},
		{name: "undeclared invariant type", old: "source_type: Source", new: "source_type: Missing", want: "undeclared source_type"},
		{name: "missing invariant type", old: "    source_type: Source\n", new: "", want: "undeclared source_type"},
		{name: "undeclared relationship", old: "relationship: references", new: "relationship: missing", want: "undeclared forward relationship"},
		{name: "inverse is not forward relationship", old: "relationship: references", new: "relationship: referenced-by", want: "undeclared forward relationship"},
		{name: "negative minimum", old: "min: 1", new: "min: -1", want: "unsupported cardinality"},
		{name: "unsupported maximum", old: "max: -1", new: "max: -2", want: "unsupported cardinality"},
		{name: "duplicate normalized invariant id", old: "    severity: warning", new: "    severity: warning\n  - id: ' source-has-target '\n    source_type: Source\n    relationship: references\n    direction: incoming\n    severity: error", want: "duplicate invariant id"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			input := strings.ReplaceAll(strictProfile, tc.old, tc.new)
			if input == strictProfile {
				t.Fatal("test did not alter profile fixture")
			}
			_, err := ParseStrict([]byte(input))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got error %v, want containing %q", err, tc.want)
			}
		})
	}
}

func TestParseStrict_RequiresOneCompleteDocument(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{name: "empty input", input: "", want: "parse profile"},
		{name: "malformed YAML", input: "version: [", want: "parse profile"},
		{name: "unsupported version", input: strings.Replace(strictProfile, "1.0", "2.0", 1), want: "unsupported profile version"},
		{name: "empty vocabulary", input: "version: \"1.0\"\nconcept_types: []\n", want: "non-empty concept_types"},
		{name: "second document", input: strictProfile + "---\nversion: \"1.0\"\n", want: "exactly one YAML document"},
		{name: "empty second document", input: strictProfile + "---\n", want: "exactly one YAML document"},
		{name: "malformed trailing document", input: strictProfile + "---\ninvalid: [", want: "parse profile"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParseStrict([]byte(tc.input))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got error %v, want containing %q", err, tc.want)
			}
		})
	}
}

func TestParseStrict_AcceptsSupportedVocabularyEvolution(t *testing.T) {
	t.Parallel()
	input := strings.Replace(strictProfile, "relationships:", "  - name: FutureType\nrelationships:", 1)
	input += `  - id: future-type-has-reference
    source_type: FutureType
    relationship: references
    direction: incoming
    min: 1
    max: -1
    severity: notification
`
	p, err := ParseStrict([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(p.ConceptTypes) != 3 || len(p.Invariants) != 2 || p.Invariants[1].SourceType != "FutureType" {
		t.Fatalf("new declarations not retained: %+v", p)
	}
}

func TestParseStrict_RejectsNonIntegerCardinalities(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		input string
	}{
		{name: "fractional minimum", input: strings.Replace(strictProfile, "min: 1", "min: 0.5", 1)},
		{name: "truncated minimum", input: strings.Replace(strictProfile, "min: 1", "min: 1.5", 1)},
		{name: "integral float minimum", input: strings.Replace(strictProfile, "min: 1", "min: 1.0", 1)},
		{name: "fractional unlimited maximum", input: strings.Replace(strictProfile, "max: -1", "max: -1.5", 1)},
		{name: "infinite maximum", input: strings.Replace(strictProfile, "max: -1", "max: .inf", 1)},
		{name: "not-a-number maximum", input: strings.Replace(strictProfile, "max: -1", "max: .nan", 1)},
		{name: "null minimum", input: strings.Replace(strictProfile, "min: 1", "min: null", 1)},
		{name: "quoted maximum", input: strings.Replace(strictProfile, "max: -1", "max: '-1'", 1)},
		{name: "aliased fractional minimum", input: strings.Replace(strictProfile, "    min: 1", "    description: &bound 0.5\n    min: *bound", 1)},
		{name: "aliased key", input: strings.Replace(strictProfile, "    min: 1", "    description: &key min\n    *key: 0.5", 1)},
		{name: "merged fractional minimum", input: strings.Replace(strictProfile, "    min: 1", "    <<: &bounds {min: 0.5}", 1)},
		{name: "aliased merged fractional maximum", input: strings.Replace(strictProfile, "    min: 1\n    max: -1", "    <<: [ &lower {min: 1}, &upper {max: -1.5} ]", 1)},
		{name: "overridden fractional merge", input: strings.Replace(strictProfile, "    min: 1", "    <<: {min: 0.5}\n    min: 1", 1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseStrict([]byte(tc.input)); err == nil {
				t.Fatal("strict loading accepted a non-integer cardinality")
			}
		})
	}
}

func TestParseStrict_AcceptsIntegerAliasesAndMergeDefaults(t *testing.T) {
	t.Parallel()
	input := strings.Replace(strictProfile, "    min: 1\n    max: -1", "    <<: {min: &lower 1, max: -1}\n    min: *lower", 1)
	p, err := ParseStrict([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if p.Invariants[0].Min != 1 || p.Invariants[0].Max != -1 {
		t.Fatalf("integer cardinality values changed: %+v", p.Invariants[0])
	}
}

func TestParseStrict_AcceptsTypesOnlyAndWildcards(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		input string
	}{
		{name: "types only", input: "version: \"1.0\"\nconcept_types:\n  - name: AnyType\n"},
		{name: "wildcard selector", input: strings.Replace(strictProfile, "source_type: Source", "source_type: '*'", 1)},
		{name: "wildcard endpoints", input: strings.Replace(strictProfile, "allowed_target_types: [Target]", "allowed_target_types: ['*']", 1)},
		{name: "unconstrained endpoints", input: strings.Replace(strictProfile, "allowed_target_types: [Target]", "allowed_target_types: []", 1)},
		{name: "existing name trimming", input: strings.Replace(strings.Replace(strictProfile, "name: references", "name: ' references '", 1), "id: source-has-target", "id: ' source-has-target '", 1)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := ParseStrict([]byte(tc.input)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLoadStrict_ReadsFileAndPreservesReadErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	p, err := LoadStrict(writeProfile(t, dir, "profile.yaml", strictProfile))
	if err != nil || len(p.Invariants) != 1 {
		t.Fatalf("LoadStrict: profile=%+v, err=%v", p, err)
	}
	if _, err := LoadStrict(filepath.Join(dir, "missing.yaml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist, got %v", err)
	}
}

func TestLoad_StrictChecksDoNotChangeLegacyLoading(t *testing.T) {
	t.Parallel()
	input := validProfile() + "future_extension: true\n"
	path := writeProfile(t, t.TempDir(), "legacy.yaml", input)
	if _, err := Load(path); err != nil {
		t.Fatalf("legacy loading changed: %v", err)
	}
	if _, err := LoadStrict(path); err == nil {
		t.Fatal("strict loading accepted unsupported field")
	}
}
