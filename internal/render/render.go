// Package render exports the existing document graph without changing its
// membership or interpreting its relationships as validation results.
package render

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nrkno/plattform-okf-mcp/internal/graph"
	"github.com/nrkno/plattform-okf-mcp/internal/parser"
)

// Options supplies the output format and metadata about the captured corpus.
// An empty Format selects Mermaid. Unindexed and Reserved identify Markdown
// files that were read but are not graph concepts; neither list creates nodes.
type Options struct {
	Format        string
	View          string
	Types         []string
	Relationships []string
	Focus         string
	Depth         int
	Scope         string
	ProfileLoaded bool
	ProfilePath   string
	InputSHA256   string
	Unindexed     []string
	Reserved      []string
	ExcludedDirs  []string
	IgnoreFile    string
	IgnoredFiles  []string
	IgnoredDirs   []string
}

// ValidateFormat rejects unsupported output formats before any corpus reads.
func ValidateFormat(format string) error {
	switch format {
	case "", "mermaid", "text", "dot", "json", "html":
		return nil
	default:
		return fmt.Errorf("unsupported render format %q (want mermaid, text, dot, json or html)", format)
	}
}

// Render returns a complete export, with deterministic ordering and no writes
// to disk or output streams. Only authored OutEdges are exported; InEdges are
// derived query views, not additional facts. The caller must not mutate g or
// opts while rendering. A successful export does not assert graph validity.
func Render(ctx context.Context, g *graph.Graph, opts Options) ([]byte, error) {
	if err := ValidateOptions(opts); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	doc, err := collect(ctx, g, opts)
	if err != nil {
		return nil, err
	}
	doc, err = selectView(ctx, g, doc, opts)
	if err != nil {
		return nil, err
	}
	var data []byte
	switch opts.Format {
	case "json":
		data, err = json.MarshalIndent(doc, "", "  ")
		if err == nil {
			data = append(data, '\n')
		}
	case "text":
		data, err = renderText(ctx, doc)
	case "html":
		data, err = renderHTML(ctx, doc)
	case "dot":
		data, err = renderDiagram(ctx, doc, false)
	default:
		data, err = renderDiagram(ctx, doc, true)
	}
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return data, nil
}

// The JSON schema is deliberately independent of graph's internal maps and
// reverse-edge representation. All collections are arrays, including when empty.
type document struct {
	ExternalRefs []parser.ExternalReference `json:"external_refs,omitempty"`

	SchemaVersion  int           `json:"schema_version"`
	Scope          string        `json:"scope"`
	ProfileLoaded  bool          `json:"profile_loaded"`
	ProfilePath    string        `json:"profile_path"`
	InputSHA256    string        `json:"input_sha256"`
	Nodes          []node        `json:"nodes"`
	Edges          []edge        `json:"edges"`
	Dangling       []dangling    `json:"dangling"`
	UnindexedFiles []string      `json:"unindexed_files"`
	ReservedFiles  []string      `json:"reserved_files"`
	ExcludedDirs   []string      `json:"excluded_directories,omitempty"`
	IgnoreFile     string        `json:"ignore_file,omitempty"`
	IgnoredFiles   []string      `json:"ignored_files,omitempty"`
	IgnoredDirs    []string      `json:"ignored_directories,omitempty"`
	View           *viewMetadata `json:"view,omitempty"`
}

type node struct {
	FilePath    string   `json:"file_path"`
	Type        string   `json:"type"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Bundle      string   `json:"bundle"`
}

type edge struct {
	Source  string `json:"source"`
	Target  string `json:"target"`
	Type    string `json:"type"`
	Heading string `json:"heading"`
	Line    int    `json:"line"`
	graph.LinkOrigin
}

type dangling struct {
	Source  string `json:"source"`
	Target  string `json:"target"`
	Heading string `json:"heading"`
	Line    int    `json:"line"`
	// Relation is presentation metadata; schema 1 retains its original shape.
	Relation string `json:"-"`
	graph.LinkOrigin
}

func collect(ctx context.Context, g *graph.Graph, opts Options) (document, error) {
	d := document{
		SchemaVersion: 1, Scope: opts.Scope, ProfileLoaded: opts.ProfileLoaded,
		ProfilePath: opts.ProfilePath, InputSHA256: opts.InputSHA256,
		Nodes: []node{}, Edges: []edge{}, Dangling: []dangling{},
		UnindexedFiles: append([]string{}, opts.Unindexed...),
		ReservedFiles:  append([]string{}, opts.Reserved...),
		ExcludedDirs:   slices.Clone(opts.ExcludedDirs),
		IgnoreFile:     opts.IgnoreFile,
		IgnoredFiles:   slices.Clone(opts.IgnoredFiles),
		IgnoredDirs:    slices.Clone(opts.IgnoredDirs),
	}
	if g == nil {
		return d, fmt.Errorf("cannot render a nil graph")
	}
	d.ExternalRefs = g.ExternalRefs
	if d.Scope == "" {
		d.Scope = "."
	}
	if err := validStrings(d.Scope, d.ProfilePath, d.InputSHA256, d.IgnoreFile); err != nil {
		return d, err
	}
	for _, group := range [][]string{d.UnindexedFiles, d.ReservedFiles, d.ExcludedDirs, d.IgnoredFiles, d.IgnoredDirs} {
		if err := validStrings(group...); err != nil {
			return d, err
		}
		slices.Sort(group)
	}
	for path, n := range g.Nodes {
		if err := ctx.Err(); err != nil {
			return d, err
		}
		if n == nil || n.FilePath != path || path == "" {
			return d, fmt.Errorf("inconsistent graph node at %q", path)
		}
		if err := validStrings(n.FilePath, n.Type, n.Title, n.Description, n.Bundle); err != nil {
			return d, err
		}
		if err := validStrings(n.Tags...); err != nil {
			return d, err
		}
		d.Nodes = append(d.Nodes, node{n.FilePath, n.Type, n.Title, n.Description, append([]string{}, n.Tags...), n.Bundle})
	}
	slices.SortFunc(d.Nodes, func(a, b node) int { return strings.Compare(a.FilePath, b.FilePath) })
	for source, edges := range g.OutEdges {
		for _, e := range edges {
			if err := ctx.Err(); err != nil {
				return d, err
			}
			if e.Source != source || g.Nodes[e.Source] == nil || g.Nodes[e.Target] == nil || e.InverseOf != "" {
				return d, fmt.Errorf("inconsistent authored edge from %q to %q", e.Source, e.Target)
			}
			if err := validStrings(e.Type, e.Heading); err != nil {
				return d, err
			}
			d.Edges = append(d.Edges, edge{e.Source, e.Target, e.Type, e.Heading, e.Line, e.LinkOrigin})
		}
	}
	slices.SortFunc(d.Edges, func(a, b edge) int {
		return cmp.Or(strings.Compare(a.Source, b.Source), strings.Compare(a.Target, b.Target),
			strings.Compare(a.Type, b.Type), strings.Compare(a.Heading, b.Heading), cmp.Compare(a.Line, b.Line), strings.Compare(a.RelationshipKey, b.RelationshipKey), cmp.Compare(a.FileLine, b.FileLine))
	})
	for _, ref := range g.Dangling {
		if err := ctx.Err(); err != nil {
			return d, err
		}
		if g.Nodes[ref.Source] == nil {
			return d, fmt.Errorf("dangling reference has no indexed source %q", ref.Source)
		}
		if err := validStrings(ref.Target, ref.Heading); err != nil {
			return d, err
		}
		relation := "untyped"
		if ref.RelationshipKey != "" && g.Profile != nil {
			relation = g.Profile.ClassifyKey(ref.RelationshipKey)
		} else if g.Profile != nil {
			if name, ok := g.Profile.ClassifyHeading(ref.Heading); ok {
				relation = name
			}
		}
		d.Dangling = append(d.Dangling, dangling{ref.Source, ref.Target, ref.Heading, ref.Line, relation, ref.LinkOrigin})
	}
	slices.SortFunc(d.Dangling, func(a, b dangling) int {
		return cmp.Or(strings.Compare(a.Source, b.Source), strings.Compare(a.Target, b.Target),
			strings.Compare(a.Heading, b.Heading), cmp.Compare(a.Line, b.Line), strings.Compare(a.RelationshipKey, b.RelationshipKey), cmp.Compare(a.FileLine, b.FileLine))
	})
	return d, ctx.Err()
}

func originText(heading string, line int, origin graph.LinkOrigin) string {
	if origin.RelationshipKey != "" {
		return fmt.Sprintf("relationship_key=%q, file line=%d", origin.RelationshipKey, origin.FileLine)
	}
	return fmt.Sprintf("heading=%q, body line=%d", heading, line)
}

func (ref dangling) commentLocation() string {
	if ref.RelationshipKey != "" {
		return fmt.Sprintf("relationship_key=%s file_line=%d", commentQuote(ref.RelationshipKey), ref.FileLine)
	}
	return fmt.Sprintf("heading=%s body_line=%d", commentQuote(ref.Heading), ref.Line)
}

func validStrings(values ...string) error {
	for _, value := range values {
		if !utf8.ValidString(value) {
			// JSON would silently replace invalid bytes, potentially making two
			// different file names appear to identify the same concept.
			return fmt.Errorf("graph export requires UTF-8 metadata and paths: %q", value)
		}
	}
	return nil
}

func renderText(ctx context.Context, d document) ([]byte, error) {
	if d.View != nil {
		return renderViewText(ctx, d)
	}
	var out strings.Builder
	fmt.Fprintln(&out, "OKF document graph")
	fmt.Fprintf(&out, "Scope: %q\nProfile loaded: %t\nProfile path: %q\nInput SHA-256: %q\n", d.Scope, d.ProfileLoaded, d.ProfilePath, d.InputSHA256)
	if d.IgnoreFile != "" {
		fmt.Fprintf(&out, "Ignore file: %q\n", d.IgnoreFile)
	}
	fmt.Fprintf(&out, "%d concepts, %d authored relationships, %d dangling references\n", len(d.Nodes), len(d.Edges), len(d.Dangling))
	fmt.Fprintln(&out, "Export only; use --validate to check document conformance and graph rules.")
	edgeIndex := 0
	for _, n := range d.Nodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fmt.Fprintf(&out, "\n%q [type=%q] %q\n", n.FilePath, n.Type, n.Title)
		for edgeIndex < len(d.Edges) && d.Edges[edgeIndex].Source == n.FilePath {
			e := d.Edges[edgeIndex]
			fmt.Fprintf(&out, "  -- %q --> %q (%s)\n", e.Type, e.Target, originText(e.Heading, e.Line, e.LinkOrigin))
			edgeIndex++
		}
	}
	if len(d.Dangling) > 0 {
		fmt.Fprintln(&out, "\nDangling references (not graph edges or concepts):")
		for _, ref := range d.Dangling {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			fmt.Fprintf(&out, "  %q -> %q (%s)\n", ref.Source, ref.Target, originText(ref.Heading, ref.Line, ref.LinkOrigin))
		}
	}
	for _, group := range []struct {
		title string
		paths []string
	}{
		{"Unindexed Markdown (no recognized frontmatter or nonempty type)", d.UnindexedFiles},
		{"Reserved Markdown (not concepts)", d.ReservedFiles},
		{"Excluded directories (not scanned)", d.ExcludedDirs},
		{"Ignored files (not validated)", d.IgnoredFiles},
		{"Ignored directories (not scanned)", d.IgnoredDirs},
	} {
		if len(group.paths) > 0 {
			fmt.Fprintf(&out, "\n%s:\n", group.title)
			for _, path := range group.paths {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				fmt.Fprintf(&out, "  %q\n", path)
			}
		}
	}
	return []byte(out.String()), nil
}

func renderDiagram(ctx context.Context, d document, mermaid bool) ([]byte, error) {
	if d.View != nil {
		return renderViewDiagram(ctx, d, mermaid)
	}
	var out strings.Builder
	comment := "  // "
	quote := dotQuote
	if mermaid {
		fmt.Fprintln(&out, "flowchart TD")
		comment, quote = "  %% ", mermaidQuote
	} else {
		fmt.Fprintln(&out, "digraph okf {")
		fmt.Fprintln(&out, "  rankdir=TB;")
	}
	fmt.Fprintf(&out, "%sExport only; use --validate to check document conformance and graph rules.\n", comment)
	fmt.Fprintf(&out, "%sscope=%s profile_loaded=%t profile_path=%s\n", comment, commentQuote(d.Scope), d.ProfileLoaded, commentQuote(d.ProfilePath))
	fmt.Fprintf(&out, "%sinput_sha256=%s\n", comment, commentQuote(d.InputSHA256))
	if d.IgnoreFile != "" {
		fmt.Fprintf(&out, "%signore_file=%s\n", comment, commentQuote(d.IgnoreFile))
	}
	fmt.Fprintf(&out, "%s%d concepts; %d authored relationships; %d dangling references\n", comment, len(d.Nodes), len(d.Edges), len(d.Dangling))
	ids := make(map[string]string, len(d.Nodes))
	for i, n := range d.Nodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id := "n" + strconv.Itoa(i)
		ids[n.FilePath] = id
		label := n.FilePath
		if n.Title != "" {
			label = n.Title + " | " + label
		}
		label = n.Type + " | " + label
		if mermaid {
			fmt.Fprintf(&out, "  %s[%s]\n", id, quote(label))
		} else {
			fmt.Fprintf(&out, "  %s [label=%s];\n", id, quote(label))
		}
	}
	for _, e := range d.Edges {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if mermaid {
			fmt.Fprintf(&out, "  %s -->|%s| %s\n", ids[e.Source], quote(e.Type), ids[e.Target])
		} else {
			fmt.Fprintf(&out, "  %s -> %s [label=%s];\n", ids[e.Source], ids[e.Target], quote(e.Type))
		}
	}
	for _, ref := range d.Dangling {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fmt.Fprintf(&out, "%sdangling source=%s target=%s %s\n", comment,
			commentQuote(ref.Source), commentQuote(ref.Target), ref.commentLocation())
	}
	for _, group := range []struct {
		name  string
		paths []string
	}{{"unindexed", d.UnindexedFiles}, {"reserved", d.ReservedFiles}, {"excluded_directory", d.ExcludedDirs}, {"ignored_file", d.IgnoredFiles}, {"ignored_directory", d.IgnoredDirs}} {
		for _, path := range group.paths {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			fmt.Fprintf(&out, "%s%s=%s\n", comment, group.name, commentQuote(path))
		}
	}
	if !mermaid {
		fmt.Fprintln(&out, "}")
	}
	return []byte(out.String()), nil
}

// visible escapes control and format characters before labels reach a viewer.
// Unlike JSON (which retains metadata), diagrams are display representations;
// a newline or bidi control in a title must not become diagram syntax or hide text.
func visible(s string) string {
	var out strings.Builder
	for _, r := range s {
		if !unicode.IsPrint(r) {
			quoted := strconv.QuoteRune(r)
			out.WriteString(quoted[1 : len(quoted)-1])
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}

// Mermaid's quoted labels support decimal entities (#34; etc.). Escape graph
// syntax, entity markers, HTML and backticks. A viewer may still interpret label
// content as Markdown, icons or math after parsing; JSON preserves original text.
// https://mermaid.js.org/syntax/flowchart.html#entity-codes-to-escape-characters
func mermaidQuote(s string) string {
	var out strings.Builder
	out.WriteByte('"')
	for _, r := range visible(s) {
		// Encode non-ASCII too: Mermaid's preprocessing uses Unicode sentinel
		// sequences for entities, which literal user text must not impersonate.
		if r > 127 || strings.ContainsRune("\"&<>#%`\\{}[]|;", r) {
			fmt.Fprintf(&out, "#%d;", r)
		} else {
			out.WriteRune(r)
		}
	}
	out.WriteByte('"')
	return out.String()
}

// DOT labels are escStrings: double backslashes prevent \N, \G, \L etc.
// from becoming layout substitutions. Labels are quoted, never HTML strings.
// https://graphviz.org/docs/attr-types/escString/
func dotQuote(s string) string {
	// Graphviz resolves HTML entities even in ordinary quoted labels. Quote
	// ampersands first so a literal "&#34;" remains that text in the SVG.
	s = strings.ReplaceAll(visible(s), "&", "&amp;")
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	return "\"" + s + "\""
}

func commentQuote(s string) string {
	// Mermaid preprocesses directives before parsing comments. Remove all
	// percent signs and braces from user-supplied comment data, even when quoted.
	return strings.NewReplacer(
		"%", `\u0025`, "{", `\u007b`, "}", `\u007d`,
		"<", `\u003c`, ">", `\u003e`, "&", `\u0026`, "`", `\u0060`,
	).Replace(strconv.Quote(s))
}
