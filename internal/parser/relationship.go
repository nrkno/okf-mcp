package parser

import (
	"fmt"
	"io/fs"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// Relationship is an authored, root-relative reference to another concept.
// Keep its key even when no profile assigns the declaration a type.
type Relationship struct {
	Key      string
	Target   string
	FileLine int
}

func parseRelationships(field *yaml.Node) ([]Relationship, error) {
	if field.Kind == 0 {
		return nil, nil
	}
	if field.Kind != yaml.MappingNode || field.ShortTag() != "!!map" {
		return nil, fmt.Errorf("relationships must map names to concept paths")
	}
	var result []Relationship
	keys := make(map[string]bool)
	for i := 0; i < len(field.Content); i += 2 {
		key, value := field.Content[i], field.Content[i+1]
		if !relationshipString(key) || keys[key.Value] {
			return nil, fmt.Errorf("relationships: expected a unique non-empty string key at file line %d", key.Line+1)
		}
		keys[key.Value] = true
		targets := []*yaml.Node{value}
		if value.Kind == yaml.SequenceNode && value.ShortTag() == "!!seq" {
			targets = value.Content
		}
		seen := make(map[string]bool)
		for _, target := range targets {
			path := target.Value
			if !relationshipString(target) || !fs.ValidPath(path) || path == "." || strings.ContainsAny(path, "\\:?#") {
				return nil, fmt.Errorf("relationships.%s: expected a canonical repository-relative concept path at file line %d", key.Value, target.Line+1)
			}
			if seen[path] {
				return nil, fmt.Errorf("relationships.%s: duplicate target %q", key.Value, path)
			}
			seen[path] = true
			// YAML positions exclude the opening frontmatter delimiter.
			result = append(result, Relationship{Key: key.Value, Target: path, FileLine: target.Line + 1})
		}
	}
	return result, nil
}

func relationshipString(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.ShortTag() == "!!str" && n.Value != "" &&
		strings.TrimSpace(n.Value) == n.Value && strings.IndexFunc(n.Value, unicode.IsControl) < 0
}
