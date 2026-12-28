// Package profile defines the schema for domain-specific relationship vocabulary,
// loads profile YAML files, validates them, and provides lookup helpers.
package profile

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// Profile describes a domain-specific graph relationship vocabulary.
type Profile struct {
	Name          string
	Version       string
	ConceptTypes  []ConceptType
	Relationships []Relationship
	Invariants    []Invariant

	aliasMap       map[string]string // normalized heading alias -> relationship name
	relByName      map[string]*Relationship
	conceptAliases map[string][]string // concept type name -> aliases
	isDefault      bool                // true only for the domain-neutral fallback
}

// ConceptType is a document category used by a profile.
type ConceptType struct {
	Name    string   // canonical type name
	Aliases []string // alternative names
}

// Relationship maps Markdown heading text to a canonical edge type.
type Relationship struct {
	Name           string   // canonical relationship name (e.g. "depends_on")
	HeadingAliases []string // normalized heading texts that map to this relationship
	Inverse        string   // inverse relationship name (e.g. "depended_on_by")
	AllowedSources []string // allowed source concept types ("*" = any)
	AllowedTargets []string // allowed target concept types ("*" = any)
}

// Invariant expresses a cardinality rule over edges of a given relationship.
type Invariant struct {
	ID           string // e.g. "P1"
	Description  string
	SourceType   string // concept type to check ("*" = all types)
	Relationship string // relationship type to check
	Direction    string // "incoming" or "outgoing"
	Min          int    // minimum required edge count (0 = no minimum)
	Max          int    // maximum allowed edge count (-1 = unlimited, 0 = forbidden)
	Severity     string // "error", "warning", or "notification"
}

// rawProfile mirrors the YAML structure for unmarshalling.
type rawProfile struct {
	Name          string         `yaml:"name"`
	Version       string         `yaml:"version"`
	ConceptTypes  []rawConcept   `yaml:"concept_types"`
	Relationships []rawRelation  `yaml:"relationships"`
	Invariants    []rawInvariant `yaml:"invariants"`
}

type rawConcept struct {
	Name    string   `yaml:"name"`
	Aliases []string `yaml:"aliases"`
}

type rawRelation struct {
	Name           string   `yaml:"name"`
	HeadingAliases []string `yaml:"heading_aliases"`
	Inverse        string   `yaml:"inverse"`
	AllowedSources []string `yaml:"allowed_source_types"`
	AllowedTargets []string `yaml:"allowed_target_types"`
}

type rawInvariant struct {
	ID           string `yaml:"id"`
	Description  string `yaml:"description"`
	SourceType   string `yaml:"source_type"`
	Relationship string `yaml:"relationship"`
	Direction    string `yaml:"direction"`
	Min          int    `yaml:"min"`
	Max          int    `yaml:"max"`
	Severity     string `yaml:"severity"`
}

// Load reads and validates a profile YAML file.
//
// Validation includes: file readable, valid YAML, version == "1.0", non-empty
// relationship names, at least one heading alias per relationship, non-empty
// invariant id/relationship/direction, valid direction and severity values,
// cardinality consistency, and I-31 heading-alias uniqueness across
// relationships. Duplicate aliases within a single relationship are
// deduplicated.
func Load(path string) (*Profile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read profile: %w", err)
	}

	var raw rawProfile
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse profile: %w", err)
	}
	return buildProfile(raw)
}

// LoadStrict reads a profile for blocking validation. It applies ParseStrict
// without changing the tolerant loading behavior used by the MCP server.
func LoadStrict(path string) (*Profile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read profile: %w", err)
	}
	return ParseStrict(data)
}

// ParseStrict parses one complete profile from an immutable input. Unknown
// fields, duplicate identifiers, undeclared references and non-integer or
// unsupported rule bounds are errors. Concept names form the canonical document
// vocabulary; aliases remain descriptive metadata, not alternative allowed types.
func ParseStrict(data []byte) (*Profile, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	var raw rawProfile
	if err := decoder.Decode(&raw); err != nil {
		return nil, fmt.Errorf("parse profile: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err != nil {
			return nil, fmt.Errorf("parse profile: %w", err)
		}
		return nil, fmt.Errorf("profile must contain exactly one YAML document")
	}
	if err := validateIntegerCardinalities(data); err != nil {
		return nil, err
	}

	p, err := buildProfile(raw)
	if err != nil {
		return nil, err
	}
	if err := validateStrict(p); err != nil {
		return nil, err
	}
	return p, nil
}

// yaml.v3 permits decoding floats into ints by truncation. Inspect the original
// tags as well as the decoded schema so a fractional bound cannot silently
// weaken a rule. Walking aliases and merge mappings also checks inherited and
// overridden explicit bounds, while the visited set handles shared YAML nodes.
func validateIntegerCardinalities(data []byte) error {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("parse profile: %w", err)
	}
	seen := make(map[*yaml.Node]bool)
	var visit func(*yaml.Node) error
	visit = func(node *yaml.Node) error {
		if node == nil || seen[node] {
			return nil
		}
		seen[node] = true
		if node.Kind == yaml.AliasNode {
			return visit(node.Alias)
		}
		if node.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(node.Content); i += 2 {
				key := dereferenceYAMLNode(node.Content[i])
				if key == nil || key.Kind != yaml.ScalarNode || (key.Value != "min" && key.Value != "max") {
					continue
				}
				value := dereferenceYAMLNode(node.Content[i+1])
				if value == nil || value.Kind != yaml.ScalarNode || value.Tag != "!!int" {
					return fmt.Errorf("profile cardinality %q on line %d must be a YAML integer", key.Value, node.Content[i].Line)
				}
			}
		}
		for _, child := range node.Content {
			if err := visit(child); err != nil {
				return err
			}
		}
		return nil
	}
	return visit(&root)
}

func dereferenceYAMLNode(node *yaml.Node) *yaml.Node {
	seen := make(map[*yaml.Node]bool)
	for node != nil && node.Kind == yaml.AliasNode {
		if seen[node] {
			return nil
		}
		seen[node] = true
		node = node.Alias
	}
	return node
}

func buildProfile(raw rawProfile) (*Profile, error) {
	if raw.Version != "1.0" {
		return nil, fmt.Errorf("unsupported profile version %q (expected %q)", raw.Version, "1.0")
	}

	p := &Profile{
		Name:          raw.Name,
		Version:       raw.Version,
		ConceptTypes:  make([]ConceptType, 0, len(raw.ConceptTypes)),
		Relationships: make([]Relationship, 0, len(raw.Relationships)),
		Invariants:    make([]Invariant, 0, len(raw.Invariants)),
	}

	for _, c := range raw.ConceptTypes {
		p.ConceptTypes = append(p.ConceptTypes, ConceptType{
			Name:    c.Name,
			Aliases: dedupStrings(c.Aliases),
		})
	}

	aliasMap := make(map[string]string)

	for _, r := range raw.Relationships {
		name := strings.TrimSpace(r.Name)
		if name == "" {
			return nil, fmt.Errorf("relationship name is empty")
		}

		aliases := dedupNormalizedAliases(r.HeadingAliases)
		if len(aliases) == 0 {
			return nil, fmt.Errorf("relationship %q has no heading aliases", name)
		}

		for _, alias := range aliases {
			if other, ok := aliasMap[alias]; ok {
				return nil, fmt.Errorf("heading alias %q is shared by relationships %q and %q", alias, other, name)
			}
			aliasMap[alias] = name
		}

		p.Relationships = append(p.Relationships, Relationship{
			Name:           name,
			HeadingAliases: aliases,
			Inverse:        r.Inverse,
			AllowedSources: r.AllowedSources,
			AllowedTargets: r.AllowedTargets,
		})
	}

	for _, inv := range raw.Invariants {
		id := strings.TrimSpace(inv.ID)
		if id == "" {
			return nil, fmt.Errorf("invariant id is empty")
		}
		if strings.TrimSpace(inv.Relationship) == "" {
			return nil, fmt.Errorf("invariant %q has empty relationship", id)
		}
		if inv.Direction != "incoming" && inv.Direction != "outgoing" {
			return nil, fmt.Errorf("invariant %q has invalid direction %q (want \"incoming\" or \"outgoing\")", id, inv.Direction)
		}
		if inv.Severity != "error" && inv.Severity != "warning" && inv.Severity != "notification" {
			return nil, fmt.Errorf("invariant %q has invalid severity %q (want \"error\", \"warning\", or \"notification\")", id, inv.Severity)
		}
		if inv.Min > 0 && inv.Max >= 0 && inv.Min > inv.Max {
			return nil, fmt.Errorf("invariant %q has contradictory cardinality min=%d max=%d", id, inv.Min, inv.Max)
		}

		p.Invariants = append(p.Invariants, Invariant{
			ID:           id,
			Description:  inv.Description,
			SourceType:   inv.SourceType,
			Relationship: inv.Relationship,
			Direction:    inv.Direction,
			Min:          inv.Min,
			Max:          inv.Max,
			Severity:     inv.Severity,
		})
	}

	p.aliasMap = aliasMap
	p.relByName = make(map[string]*Relationship, len(p.Relationships))
	for i := range p.Relationships {
		p.relByName[p.Relationships[i].Name] = &p.Relationships[i]
	}
	p.conceptAliases = make(map[string][]string, len(p.ConceptTypes))
	for i := range p.ConceptTypes {
		p.conceptAliases[p.ConceptTypes[i].Name] = p.ConceptTypes[i].Aliases
	}

	return p, nil
}

func validateStrict(p *Profile) error {
	if len(p.ConceptTypes) == 0 {
		return fmt.Errorf("strict profile requires a non-empty concept_types vocabulary")
	}
	concepts := make(map[string]bool, len(p.ConceptTypes))
	for _, c := range p.ConceptTypes {
		if c.Name == "" || strings.TrimSpace(c.Name) != c.Name || c.Name == "*" {
			return fmt.Errorf("concept name %q must be non-empty, trimmed and not the wildcard", c.Name)
		}
		if concepts[c.Name] {
			return fmt.Errorf("duplicate concept name %q", c.Name)
		}
		concepts[c.Name] = true
	}

	relationships := make(map[string]bool, len(p.Relationships))
	for _, r := range p.Relationships {
		if r.Name == "untyped" {
			return fmt.Errorf("relationship name %q is reserved for unclassified links", r.Name)
		}
		if relationships[r.Name] {
			return fmt.Errorf("duplicate relationship name %q", r.Name)
		}
		relationships[r.Name] = true
		for _, typ := range r.AllowedSources {
			if typ != "*" && !concepts[typ] {
				return fmt.Errorf("relationship %q has undeclared allowed_source_types reference %q", r.Name, typ)
			}
		}
		for _, typ := range r.AllowedTargets {
			if typ != "*" && !concepts[typ] {
				return fmt.Errorf("relationship %q has undeclared allowed_target_types reference %q", r.Name, typ)
			}
		}
	}

	invariants := make(map[string]bool, len(p.Invariants))
	for _, inv := range p.Invariants {
		if invariants[inv.ID] {
			return fmt.Errorf("duplicate invariant id %q", inv.ID)
		}
		invariants[inv.ID] = true
		if inv.SourceType != "*" && !concepts[inv.SourceType] {
			return fmt.Errorf("invariant %q has undeclared source_type reference %q (use \"*\" explicitly for all types)", inv.ID, inv.SourceType)
		}
		if !relationships[inv.Relationship] {
			return fmt.Errorf("invariant %q has undeclared forward relationship reference %q", inv.ID, inv.Relationship)
		}
		if inv.Min < 0 || inv.Max < -1 {
			return fmt.Errorf("invariant %q has unsupported cardinality min=%d max=%d (min must be non-negative; max must be -1 or non-negative)", inv.ID, inv.Min, inv.Max)
		}
	}
	return nil
}

// Default returns the empty domain-neutral profile. All links classify as
// "untyped" when this profile is used.
func Default() *Profile {
	return &Profile{
		ConceptTypes:  []ConceptType{},
		Relationships: []Relationship{},
		Invariants:    []Invariant{},
		isDefault:     true,
	}
}

// IsDefault reports whether p is the domain-neutral fallback or nil. A loaded
// profile remains defined even when it declares no relationships or invariants.
func (p *Profile) IsDefault() bool {
	return p == nil || p.isDefault
}

// ClassifyHeading maps a Markdown heading to a relationship name.
// The heading is normalized before matching; returns ("", false) when no
// relationship claims the heading.
func (p *Profile) ClassifyHeading(heading string) (string, bool) {
	norm := normalizeHeading(heading)
	if norm == "" {
		return "", false
	}
	name, ok := p.aliasMap[norm]
	return name, ok
}

// ClassifyKey matches a frontmatter key to an exact profile name. Heading
// aliases belong to Markdown sections and do not type arbitrary metadata.
func (p *Profile) ClassifyKey(key string) string {
	if _, ok := p.relByName[key]; ok {
		return key
	}
	return "untyped"
}

// InverseName returns the inverse relationship name for relName. If the
// profile does not define an inverse, it returns the generic fallback
// "referenced_by".
func (p *Profile) InverseName(relName string) string {
	if r, ok := p.relByName[relName]; ok && r.Inverse != "" {
		return r.Inverse
	}
	return "referenced_by"
}

// IsAllowedSource reports whether sourceType may be the source of relName.
// The wildcard "*" allows any type.
func (p *Profile) IsAllowedSource(relName, sourceType string) bool {
	r, ok := p.relByName[relName]
	if !ok {
		return false
	}
	return containsWildcardOrMatch(r.AllowedSources, sourceType)
}

// IsAllowedTarget reports whether targetType may be the target of relName.
// The wildcard "*" allows any type.
func (p *Profile) IsAllowedTarget(relName, targetType string) bool {
	r, ok := p.relByName[relName]
	if !ok {
		return false
	}
	return containsWildcardOrMatch(r.AllowedTargets, targetType)
}

// ConceptTypeAliases returns the aliases for a concept type, or nil if the
// type is not defined. The returned slice is owned by the Profile and must not
// be modified by the caller.
func (p *Profile) ConceptTypeAliases(typeName string) []string {
	return p.conceptAliases[typeName]
}

// normalizeHeading lowercases a heading and collapses consecutive whitespace.
func normalizeHeading(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	lastSpace := true
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
		} else {
			b.WriteRune(r)
			lastSpace = false
		}
	}
	return strings.TrimSpace(b.String())
}

// dedupNormalizedAliases removes duplicate and empty aliases after
// normalization. Aliases within a single relationship are deduplicated rather
// than rejected.
func dedupNormalizedAliases(aliases []string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(aliases))
	for _, a := range aliases {
		norm := normalizeHeading(a)
		if norm == "" {
			continue
		}
		if _, ok := seen[norm]; ok {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out
}

func dedupStrings(ss []string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, len(ss))
	for _, s := range ss {
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func containsWildcardOrMatch(list []string, value string) bool {
	// An empty/nil allow-list means "any type allowed" (wildcard).
	if len(list) == 0 {
		return true
	}
	for _, item := range list {
		if item == "*" || item == value {
			return true
		}
	}
	return false
}
