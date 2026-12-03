package render_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/graph"
	"github.com/nrkno/plattform-okf-mcp/internal/render"
)

func fixture() *graph.Graph {
	a := &graph.Node{FilePath: "docs/a.md", Type: "requirement", Title: "Same title", Description: "A description", Tags: []string{"traceability", "docs"}, Bundle: "docs"}
	b := &graph.Node{FilePath: "docs/b.md", Type: "architecture", Title: "Same title", Bundle: "docs"}
	c := &graph.Node{FilePath: "docs/isolated.md", Type: "future-type", Title: "Isolated"}
	ab := graph.Edge{Source: a.FilePath, Target: b.FilePath, Type: "implemented-by", Heading: "Implemented by", Line: 5}
	return &graph.Graph{
		Nodes: map[string]*graph.Node{c.FilePath: c, b.FilePath: b, a.FilePath: a},
		OutEdges: map[string][]graph.Edge{
			b.FilePath: {{Source: b.FilePath, Target: a.FilePath, Type: "untyped", Line: 2}},
			a.FilePath: {ab, {Source: a.FilePath, Target: a.FilePath, Type: "related", Line: 8}, ab},
		},
		InEdges:  map[string][]graph.Edge{b.FilePath: {{Source: a.FilePath, Target: b.FilePath, Type: "must-not-export-inverse", InverseOf: ab.Type}}},
		Dangling: []graph.DanglingRef{{Source: a.FilePath, Target: "missing%20file.md#part", Heading: "Derived from", Line: 7}},
	}
}

func TestJSONPreservesGraphFacts(t *testing.T) {
	t.Parallel()
	data, err := render.Render(t.Context(), fixture(), render.Options{
		Format: "json", Scope: "docs", ProfileLoaded: true, ProfilePath: ".okf-profile.yaml", InputSHA256: "fingerprint",
		Unindexed: []string{"README.md"}, Reserved: []string{"docs/log.md", "docs/index.md"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		SchemaVersion int    `json:"schema_version"`
		Scope         string `json:"scope"`
		ProfileLoaded bool   `json:"profile_loaded"`
		ProfilePath   string `json:"profile_path"`
		InputSHA256   string `json:"input_sha256"`
		Nodes         []struct {
			FilePath    string   `json:"file_path"`
			Type        string   `json:"type"`
			Title       string   `json:"title"`
			Description string   `json:"description"`
			Tags        []string `json:"tags"`
			Bundle      string   `json:"bundle"`
		} `json:"nodes"`
		Edges []struct {
			Source  string `json:"source"`
			Target  string `json:"target"`
			Type    string `json:"type"`
			Heading string `json:"heading"`
			Line    int    `json:"line"`
		} `json:"edges"`
		Dangling []struct {
			Source  string `json:"source"`
			Target  string `json:"target"`
			Heading string `json:"heading"`
			Line    int    `json:"line"`
		} `json:"dangling"`
		Unindexed []string `json:"unindexed_files"`
		Reserved  []string `json:"reserved_files"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.SchemaVersion != 1 || got.Scope != "docs" || !got.ProfileLoaded || got.ProfilePath != ".okf-profile.yaml" || got.InputSHA256 != "fingerprint" {
		t.Fatalf("metadata was not retained: %s", data)
	}
	if len(got.Nodes) != 3 || len(got.Edges) != 4 || len(got.Dangling) != 1 {
		t.Fatalf("lost or invented graph facts: %s", data)
	}
	if n := got.Nodes[0]; n.FilePath != "docs/a.md" || n.Type != "requirement" || n.Title != "Same title" || n.Description != "A description" || n.Bundle != "docs" || !slices.Equal(n.Tags, []string{"traceability", "docs"}) {
		t.Fatalf("node metadata changed: %+v", n)
	}
	if n := got.Nodes[2]; n.FilePath != "docs/isolated.md" || n.Type != "future-type" || n.Tags == nil {
		t.Fatalf("isolated or future-type node missing: %+v", n)
	}
	if got.Edges[1] != got.Edges[2] || got.Edges[1].Source != "docs/a.md" || got.Edges[1].Target != "docs/b.md" || got.Edges[1].Type != "implemented-by" || got.Edges[1].Heading != "Implemented by" || got.Edges[1].Line != 5 {
		t.Fatalf("duplicate authored relationship/provenance was not retained: %+v", got.Edges)
	}
	if got.Edges[0].Source != got.Edges[0].Target || got.Edges[3].Target != got.Edges[0].Source || got.Edges[3].Type != "untyped" {
		t.Fatalf("self edge, cycle or untyped relationship changed: %+v", got.Edges)
	}
	if ref := got.Dangling[0]; ref.Source != "docs/a.md" || ref.Target != "missing%20file.md#part" || ref.Heading != "Derived from" || ref.Line != 7 {
		t.Fatalf("raw dangling reference changed: %+v", ref)
	}
	if !slices.Equal(got.Unindexed, []string{"README.md"}) || !slices.Equal(got.Reserved, []string{"docs/index.md", "docs/log.md"}) || bytes.Contains(data, []byte("must-not-export-inverse")) {
		t.Fatalf("wrong exclusions or derived inverse exported: %s", data)
	}
}

func TestDeterministicAllFormatsWithoutMutation(t *testing.T) {
	t.Parallel()
	for _, format := range []string{"mermaid", "text", "dot", "json"} {
		t.Run(format, func(t *testing.T) {
			t.Parallel()
			g := fixture()
			original, err := json.Marshal(g)
			if err != nil {
				t.Fatal(err)
			}
			opts := render.Options{Format: format, Unindexed: []string{"z.md", "a.md"}, Reserved: []string{"log.md", "index.md"}}
			first, err := render.Render(t.Context(), g, opts)
			if err != nil {
				t.Fatal(err)
			}
			after, err := json.Marshal(g)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(original, after) || opts.Unindexed[0] != "z.md" || opts.Reserved[0] != "log.md" {
				t.Fatal("rendering mutated caller-owned graph or option slices")
			}
			permuted := fixture()
			slices.Reverse(permuted.OutEdges["docs/a.md"])
			permuted.Nodes = map[string]*graph.Node{"docs/a.md": permuted.Nodes["docs/a.md"], "docs/isolated.md": permuted.Nodes["docs/isolated.md"], "docs/b.md": permuted.Nodes["docs/b.md"]}
			slices.Reverse(opts.Unindexed)
			slices.Reverse(opts.Reserved)
			for range 5 {
				got, err := render.Render(t.Context(), permuted, opts)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(first, got) {
					t.Fatalf("nondeterministic %s export:\n%s\n%s", format, first, got)
				}
			}
		})
	}
}

func TestEscapesDisplaySyntaxAndPreservesJSON(t *testing.T) {
	t.Parallel()
	const hostile = "end\"] --> injected[\"x\n%%{init: {\"securityLevel\":\"loose\"}}%%\nclick n0 \"javascript:alert(1)\"\n<script>&#34;`markdown`|\\N\\G\x1b[31m\u202e ﬂ°°60¶ß Ω 😀"
	g := fixture()
	g.Nodes["docs/a.md"].Title = hostile
	g.OutEdges["docs/a.md"][0].Type = hostile
	g.Dangling[0].Target = hostile
	g.Dangling[0].Heading = hostile
	artifactDir := t.ArtifactDir()
	for _, format := range []string{"mermaid", "text", "dot", "json"} {
		t.Run(format, func(t *testing.T) {
			data, err := render.Render(t.Context(), g, render.Options{Format: format, Scope: hostile, Unindexed: []string{hostile}})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(artifactDir, "hostile."+format), data, 0o600); err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(data, []byte{0x1b}) {
				t.Fatal("terminal escape leaked into export")
			}
			if format == "json" {
				var value map[string]any
				if err := json.Unmarshal(data, &value); err != nil {
					t.Fatal(err)
				}
				if value["scope"] != hostile {
					t.Fatal("JSON did not preserve raw metadata")
				}
				return
			}
			if bytes.Contains(data, []byte("\u202e")) {
				t.Fatal("bidi control leaked into display output")
			}
			if format == "mermaid" {
				if !bytes.HasPrefix(data, []byte("flowchart TD\n")) || bytes.Contains(data, []byte("%%{")) || bytes.Contains(data, []byte("<script>")) || bytes.Contains(data, []byte("`markdown`")) {
					t.Fatalf("unsafe Mermaid syntax: %s", data)
				}
				if got := len(regexp.MustCompile(`(?m)^  n[0-9]+\["`).FindAll(data, -1)); got != 3 {
					t.Fatalf("got %d node declarations: %s", got, data)
				}
				if got := len(regexp.MustCompile(`(?m)^  n[0-9]+ -->\|"`).FindAll(data, -1)); got != 4 {
					t.Fatalf("got %d edge declarations: %s", got, data)
				}
				if bytes.Contains(data, []byte("\nclick")) {
					t.Fatal("injected Mermaid click directive")
				}
				// Inspect declarations separately: comments retain readable Unicode
				// but are stripped before Mermaid processes label entities.
				for _, line := range strings.Split(string(data), "\n") {
					if strings.HasPrefix(line, "  n") && strings.Contains(line, "ﬂ°°") {
						t.Fatal("Mermaid internal entity sentinel was not escaped")
					}
				}
			}
			if format == "dot" {
				if !bytes.HasPrefix(data, []byte("digraph okf {\n")) || bytes.HasPrefix(data, []byte("strict")) {
					t.Fatal("wrong DOT graph kind")
				}
				if !bytes.Contains(data, []byte(`\\N\\G`)) {
					t.Fatalf("Graphviz substitutions not escaped: %s", data)
				}
				if !bytes.Contains(data, []byte(`&amp;#34;`)) {
					t.Fatal("Graphviz would reinterpret literal character entities")
				}
				if got := len(regexp.MustCompile(`(?m)^  n[0-9]+ \[label="`).FindAll(data, -1)); got != 3 {
					t.Fatalf("got %d node declarations: %s", got, data)
				}
				if got := len(regexp.MustCompile(`(?m)^  n[0-9]+ -> n[0-9]+ \[label="`).FindAll(data, -1)); got != 4 {
					t.Fatalf("got %d edge declarations: %s", got, data)
				}
			}
		})
	}
	t.Logf("Parser verification fixtures: %s", artifactDir)
}

func TestEmptyGraphAndDefaultFormat(t *testing.T) {
	t.Parallel()
	g := &graph.Graph{}
	for _, format := range []string{"", "mermaid", "text", "dot", "json"} {
		t.Run(format, func(t *testing.T) {
			data, err := render.Render(t.Context(), g, render.Options{Format: format})
			if err != nil {
				t.Fatal(err)
			}
			if format == "" && !bytes.HasPrefix(data, []byte("flowchart TD\n")) {
				t.Fatal("default is not Mermaid")
			}
			if format == "json" {
				var value map[string]any
				if err := json.Unmarshal(data, &value); err != nil {
					t.Fatal(err)
				}
				for _, key := range []string{"nodes", "edges", "dangling", "unindexed_files", "reserved_files"} {
					if !reflect.DeepEqual(value[key], []any{}) {
						t.Fatalf("%s is not an empty array: %s", key, data)
					}
				}
				if value["profile_loaded"] != false || value["scope"] != "." {
					t.Fatalf("wrong empty graph metadata: %s", data)
				}
			}
		})
	}
}

func TestRejectsIncompleteGraphAndUnsupportedFormats(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		change func(*graph.Graph)
	}{
		{"nil node", func(g *graph.Graph) { g.Nodes["docs/a.md"] = nil }},
		{"mismatched path", func(g *graph.Graph) { g.Nodes["docs/a.md"].FilePath = "another.md" }},
		{"unknown target", func(g *graph.Graph) { g.OutEdges["docs/a.md"][0].Target = "missing.md" }},
		{"unknown source", func(g *graph.Graph) { g.OutEdges["docs/a.md"][0].Source = "missing.md" }},
		{"derived edge", func(g *graph.Graph) { g.OutEdges["docs/a.md"][0].InverseOf = "inverse" }},
		{"unknown dangling source", func(g *graph.Graph) { g.Dangling[0].Source = "missing.md" }},
		{"invalid utf8", func(g *graph.Graph) { g.Nodes["docs/a.md"].Title = string([]byte{255}) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := fixture()
			tc.change(g)
			if data, err := render.Render(t.Context(), g, render.Options{}); err == nil || data != nil {
				t.Fatalf("incomplete graph produced data: %s, %v", data, err)
			}
		})
	}
	if data, err := render.Render(t.Context(), nil, render.Options{}); err == nil || data != nil {
		t.Fatal("nil graph accepted")
	}
	if data, err := render.Render(t.Context(), fixture(), render.Options{Format: "svg"}); err == nil || data != nil || !strings.Contains(err.Error(), "mermaid, text, dot, json or html") {
		t.Fatalf("unsupported format: %s, %v", data, err)
	}
	if err := render.ValidateFormat(""); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if data, err := render.Render(ctx, fixture(), render.Options{}); !errors.Is(err, context.Canceled) || data != nil {
		t.Fatalf("cancellation: %s, %v", data, err)
	}
}
