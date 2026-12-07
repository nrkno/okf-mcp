package parser

import (
	"cmp"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// ExternalReference declares a relationship to a repository-relative artifact.
// Document is assigned from the indexed source path, never from authored input.
type ExternalReference struct {
	Document string `json:"document"`
	Relation string `json:"relation"`
	Path     string `json:"path"`
	Symbol   string `json:"symbol,omitempty"`
}

var externalRelation = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)

func parseExternalReferences(field *yaml.Node) ([]ExternalReference, error) {
	if field.Kind == 0 {
		return nil, nil
	}
	if field.Kind != yaml.SequenceNode || field.ShortTag() != "!!seq" {
		return nil, fmt.Errorf("external_refs must be a sequence of mappings")
	}
	refs := make([]ExternalReference, 0, len(field.Content))
	seen := make(map[ExternalReference]bool, len(field.Content))
	for i, item := range field.Content {
		ref, err := decodeExternalReference(item)
		if err != nil {
			return nil, fmt.Errorf("external_refs[%d]: %w", i, err)
		}
		if seen[ref] {
			return nil, fmt.Errorf("external_refs[%d]: duplicate declaration", i)
		}
		seen[ref] = true
		refs = append(refs, ref)
	}
	slices.SortFunc(refs, func(a, b ExternalReference) int {
		return cmp.Or(strings.Compare(a.Relation, b.Relation), strings.Compare(a.Path, b.Path), strings.Compare(a.Symbol, b.Symbol))
	})
	return refs, nil
}

func decodeExternalReference(item *yaml.Node) (ExternalReference, error) {
	var ref ExternalReference
	if item.Kind != yaml.MappingNode || item.ShortTag() != "!!map" {
		return ref, fmt.Errorf("expected a mapping with relation, path and optional symbol")
	}
	for i := 0; i < len(item.Content); i += 2 {
		key, value := item.Content[i], item.Content[i+1]
		if key.Kind != yaml.ScalarNode || key.ShortTag() != "!!str" {
			return ref, fmt.Errorf("expected a string field name")
		}
		var dst *string
		switch key.Value {
		case "relation":
			dst = &ref.Relation
		case "path":
			dst = &ref.Path
		case "symbol":
			dst = &ref.Symbol
		default:
			return ref, fmt.Errorf("unknown field %q", key.Value)
		}
		if *dst != "" {
			return ref, fmt.Errorf("duplicate field %q", key.Value)
		}
		if value.Kind != yaml.ScalarNode || value.ShortTag() != "!!str" ||
			value.Value == "" || strings.TrimSpace(value.Value) != value.Value ||
			strings.IndexFunc(value.Value, unicode.IsControl) >= 0 {
			return ref, fmt.Errorf("%s must be a non-empty string without surrounding whitespace or control characters", key.Value)
		}
		*dst = value.Value
	}
	if !externalRelation.MatchString(ref.Relation) {
		return ref, fmt.Errorf("relation must be a lower_snake_case identifier starting with a letter")
	}
	if !fs.ValidPath(ref.Path) || ref.Path == "." || strings.ContainsAny(ref.Path, `\:`) {
		return ref, fmt.Errorf("path must be a canonical repository-relative file path using forward slashes")
	}
	return ref, nil
}
