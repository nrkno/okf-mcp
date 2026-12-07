package render_test

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/graph"
	"github.com/nrkno/plattform-okf-mcp/internal/parser"
	"github.com/nrkno/plattform-okf-mcp/internal/profile"
	"github.com/nrkno/plattform-okf-mcp/internal/render"
)

type exportedCounts struct {
	Concepts      int `json:"concepts"`
	Relationships int `json:"relationships"`
	Dangling      int `json:"dangling"`
}

type exportedView struct {
	ExternalRefs  []parser.ExternalReference `json:"external_refs"`
	SchemaVersion int                        `json:"schema_version"`
	Nodes         []struct {
		FilePath string `json:"file_path"`
	} `json:"nodes"`
	Edges []struct {
		Source, Target, Type, Heading string
		Line                          int
	} `json:"edges"`
	Dangling []struct {
		Source, Target, Heading string
		Line                    int
	} `json:"dangling"`
	View *struct {
		Mode, Focus                  string
		Depth                        int
		Original, Included, Excluded exportedCounts
		Groups                       []struct {
			ID, Key, Label, Type string
			Members              []string
			Dangling             int
		}
		Connections []struct {
			Source, Target, Type string
			Count                int
		}
	} `json:"view"`
}

func viewFixture(t *testing.T) *graph.Graph {
	t.Helper()
	g := fixture()
	var err error
	g.Profile, err = profile.ParseStrict([]byte(`name: views
version: "1.0"
concept_types:
  - name: requirement
  - name: architecture
  - name: unused
relationships:
  - name: implemented-by
    heading_aliases: [Implemented by]
  - name: related
    heading_aliases: [Related]
  - name: derived-from
    heading_aliases: [Derived from]
  - name: planned
    heading_aliases: [Planned]
`))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func exportView(t *testing.T, g *graph.Graph, opts render.Options) (exportedView, []byte) {
	t.Helper()
	opts.Format, opts.ProfileLoaded = "json", g.Profile != nil
	data, err := render.Render(t.Context(), g, opts)
	if err != nil {
		t.Fatal(err)
	}
	var got exportedView
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	return got, data
}

func TestViewSelectionCountsAndDangling(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		opts render.Options
		want exportedCounts
	}{
		{"semantic", render.Options{View: "semantic"}, exportedCounts{3, 3, 1}},
		{"type restricts endpoints", render.Options{Types: []string{"requirement"}}, exportedCounts{1, 1, 1}},
		{"relationship retains isolated concepts", render.Options{Relationships: []string{"implemented-by"}}, exportedCounts{3, 2, 0}},
		{"dangling relationship classification", render.Options{Relationships: []string{"derived-from"}}, exportedCounts{3, 0, 1}},
		{"untyped relationship classification", render.Options{Relationships: []string{"untyped"}}, exportedCounts{3, 1, 0}},
		{"declared unused type", render.Options{Types: []string{"unused"}}, exportedCounts{0, 0, 0}},
		{"observed undeclared type", render.Options{Types: []string{"future-type"}}, exportedCounts{1, 0, 0}},
		{"declared unused relationship", render.Options{Relationships: []string{"planned"}}, exportedCounts{3, 0, 0}},
		{"focus depth zero", render.Options{Focus: "docs/b.md"}, exportedCounts{1, 0, 0}},
		{"focus depth one", render.Options{Focus: "./docs/b.md", Depth: 1}, exportedCounts{2, 4, 1}},
		{"focus depth zero keeps authored self edge", render.Options{Focus: "docs/a.md"}, exportedCounts{1, 1, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, data := exportView(t, viewFixture(t), tc.opts)
			if got.SchemaVersion != 2 || got.View == nil {
				t.Fatalf("view schema missing: %s", data)
			}
			if got.View.Original != (exportedCounts{3, 4, 1}) || got.View.Included != tc.want {
				t.Fatalf("wrong counts: %s", data)
			}
			wantExcluded := exportedCounts{3 - tc.want.Concepts, 4 - tc.want.Relationships, 1 - tc.want.Dangling}
			if got.View.Excluded != wantExcluded || len(got.Nodes) != tc.want.Concepts || len(got.Edges) != tc.want.Relationships || len(got.Dangling) != tc.want.Dangling {
				t.Fatalf("counts do not reconcile with canonical facts: %s", data)
			}
			if bytes.Contains(data, []byte("must-not-export-inverse")) {
				t.Fatal("inverse query fact leaked into view")
			}
		})
	}
}

func TestFocusTraversesIncomingButPreservesAuthoredDirection(t *testing.T) {
	t.Parallel()
	g := viewFixture(t)
	g.Nodes["docs/d.md"] = &graph.Node{FilePath: "docs/d.md", Type: "requirement"}
	g.OutEdges["docs/isolated.md"] = []graph.Edge{{Source: "docs/isolated.md", Target: "docs/b.md", Type: "related"}}
	g.OutEdges["docs/d.md"] = []graph.Edge{{Source: "docs/d.md", Target: "docs/isolated.md", Type: "related"}}
	for _, tc := range []struct{ depth, nodes, edges int }{{0, 1, 0}, {1, 2, 1}, {2, 3, 2}, {20, 3, 2}} {
		got, data := exportView(t, g, render.Options{Focus: "docs/b.md", Depth: tc.depth, Relationships: []string{"related"}})
		if len(got.Nodes) != tc.nodes || len(got.Edges) != tc.edges {
			t.Fatalf("depth %d: %s", tc.depth, data)
		}
		for _, edge := range got.Edges {
			if edge.Source == "docs/b.md" || (edge.Source == "docs/isolated.md" && edge.Target != "docs/b.md") {
				t.Fatalf("authored incoming edge reversed: %s", data)
			}
		}
	}
}

func TestFocusPreservesNativeCapturedPaths(t *testing.T) {
	t.Parallel()
	center, neighbor := filepath.Join("docs", "nested", "center.md"), filepath.Join("docs", "neighbor.md")
	g := &graph.Graph{
		Nodes: map[string]*graph.Node{
			center:   {FilePath: center, Type: "requirement"},
			neighbor: {FilePath: neighbor, Type: "architecture"},
		},
		OutEdges: map[string][]graph.Edge{
			neighbor: {{Source: neighbor, Target: center, Type: "untyped"}},
		},
	}
	// On Windows these requests include both native and slash spellings while
	// the captured graph keys remain native. This does not require filesystem I/O.
	for _, requested := range []string{center, "./" + filepath.ToSlash(center), "docs/another/../nested/center.md"} {
		got, data := exportView(t, g, render.Options{Focus: requested, Depth: 1})
		if got.View.Focus != center || len(got.Nodes) != 2 || len(got.Edges) != 1 || got.Edges[0].Source != neighbor || got.Edges[0].Target != center {
			t.Fatalf("native captured identity changed for %q: %s", requested, data)
		}
	}
	// A caller-supplied graph can instead use a non-normalized path spelling.
	// Selection must still return that exact source identity, not rewrite it.
	const captured = "docs/./center.md"
	g = &graph.Graph{Nodes: map[string]*graph.Node{captured: {FilePath: captured, Type: "requirement"}}}
	got, data := exportView(t, g, render.Options{Focus: "docs/center.md"})
	if got.View.Focus != captured || len(got.Nodes) != 1 || got.Nodes[0].FilePath != captured {
		t.Fatalf("normalized request replaced captured identity: %s", data)
	}
}

func TestFocusRejectsAmbiguousNormalizedPaths(t *testing.T) {
	t.Parallel()
	g := &graph.Graph{Nodes: map[string]*graph.Node{
		"docs/center.md":   {FilePath: "docs/center.md", Type: "requirement"},
		"docs/./center.md": {FilePath: "docs/./center.md", Type: "requirement"},
	}}
	data, err := render.Render(t.Context(), g, render.Options{Format: "json", Focus: "docs/center.md"})
	if data != nil || err == nil || !strings.Contains(err.Error(), "ambiguous between captured paths") {
		t.Fatalf("ambiguous selection produced artifact: %s, %v", data, err)
	}
}

func TestAggregateViewKeepsCanonicalFactsAndMultiplicity(t *testing.T) {
	t.Parallel()
	g := viewFixture(t)
	g.Nodes["docs/a2.md"] = &graph.Node{FilePath: "docs/a2.md", Type: "requirement", Bundle: "docs"}
	g.OutEdges["docs/a2.md"] = []graph.Edge{{Source: "docs/a2.md", Target: "docs/b.md", Type: "implemented-by", Heading: "Implemented by", Line: 10}}
	for _, mode := range []string{"overview", "bundles"} {
		got, data := exportView(t, g, render.Options{View: mode})
		if len(got.Nodes) != 4 || len(got.Edges) != 5 || len(got.Dangling) != 1 {
			t.Fatalf("aggregate changed canonical facts: %s", data)
		}
		members, occurrences, refs := 0, 0, 0
		for _, group := range got.View.Groups {
			members += len(group.Members)
			refs += group.Dangling
			if mode == "overview" && group.Key == "requirement" && !slices.Equal(group.Members, []string{"docs/a.md", "docs/a2.md"}) {
				t.Fatalf("wrong group membership: %s", data)
			}
		}
		for _, connection := range got.View.Connections {
			occurrences += connection.Count
			if connection.Type == "implemented-by" && connection.Count != 3 {
				t.Fatalf("duplicate links or unique source were lost: %s", data)
			}
		}
		if members != 4 || occurrences != 5 || refs != 1 {
			t.Fatalf("projection cannot be reconciled to canonical records: %s", data)
		}
		if mode == "overview" && len(got.View.Groups) != 3 || mode == "bundles" && len(got.View.Groups) != 2 {
			t.Fatalf("wrong aggregate count: %s", data)
		}
	}
}

func TestExplicitFullPreservesLegacyExport(t *testing.T) {
	t.Parallel()
	for _, format := range []string{"json", "mermaid", "dot", "text"} {
		base, err := render.Render(t.Context(), fixture(), render.Options{Format: format})
		if err != nil {
			t.Fatal(err)
		}
		full, err := render.Render(t.Context(), fixture(), render.Options{Format: format, View: "full"})
		if err != nil || !bytes.Equal(base, full) {
			t.Fatalf("explicit full changed legacy export %s: %v", format, err)
		}
		if format == "json" && (bytes.Contains(full, []byte(`"view"`)) || !bytes.Contains(full, []byte(`"schema_version": 1`))) {
			t.Fatalf("legacy JSON schema changed: %s", full)
		}
	}
}

func TestViewValidation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		opts render.Options
		want string
	}{
		{render.Options{View: "mystery"}, "unsupported render view"},
		{render.Options{View: "focused"}, "requires --render-focus"},
		{render.Options{Focus: "docs/a.md", View: "overview"}, "requires --render-view focused"},
		{render.Options{Focus: "../a.md"}, "relative to the working-directory root"},
		{render.Options{Focus: "/docs/a.md"}, "relative to the working-directory root"},
		{render.Options{Focus: "docs/a.md", Depth: -1}, "between 0 and 20"},
		{render.Options{Focus: "docs/a.md", Depth: 21}, "between 0 and 20"},
		{render.Options{Depth: 1}, "requires --render-focus"},
		{render.Options{Types: []string{""}}, "empty selector"},
		{render.Options{Types: []string{"Requirement"}}, "unknown --render-type"},
		{render.Options{Relationships: []string{"implemented"}}, "unknown --render-relationship"},
		{render.Options{Focus: "docs/missing.md"}, "not indexed"},
		{render.Options{Focus: "docs/a.md", Types: []string{"architecture"}}, "excluded by --render-type"},
		{render.Options{View: "semantic", Relationships: []string{"untyped"}}, "excludes untyped"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			tc.opts.ProfileLoaded = true
			data, err := render.Render(t.Context(), viewFixture(t), tc.opts)
			if data != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got data=%s err=%v, want %s", data, err, tc.want)
			}
		})
	}
	g := fixture()
	if data, err := render.Render(t.Context(), g, render.Options{View: "semantic"}); data != nil || err == nil || !strings.Contains(err.Error(), "requires a loaded profile") {
		t.Fatalf("profile-free semantic view accepted: %s, %v", data, err)
	}
	for _, view := range []string{"overview", "bundles"} {
		if _, err := render.Render(t.Context(), g, render.Options{View: view}); err != nil {
			t.Fatalf("profile-free %s view: %v", view, err)
		}
	}
}

func TestViewDeterminismAndSafeDisplay(t *testing.T) {
	t.Parallel()
	for _, format := range []string{"json", "mermaid", "dot", "text"} {
		for _, mode := range []string{"semantic", "overview", "bundles", "focused"} {
			g := viewFixture(t)
			g.Nodes["docs/a.md"].Title = "hostile\"]-->injected[\"node\n%%{init:danger}%% <script>\u202e"
			opts := render.Options{Format: format, View: mode, ProfileLoaded: true, Types: []string{"requirement", "architecture", "requirement"}}
			if mode == "focused" {
				opts.Focus, opts.Depth = "docs/a.md", 1
			}
			first, err := render.Render(t.Context(), g, opts)
			if err != nil {
				t.Fatal(err)
			}
			slices.Reverse(g.OutEdges["docs/a.md"])
			slices.Reverse(opts.Types)
			again, err := render.Render(t.Context(), g, opts)
			if err != nil || !bytes.Equal(first, again) {
				t.Fatalf("nondeterministic %s/%s: %v", mode, format, err)
			}
			if format != "json" && (bytes.Contains(first, []byte("\u202e")) || format == "mermaid" && bytes.Contains(first, []byte("%%{"))) {
				t.Fatalf("unsafe display metadata in %s/%s: %s", mode, format, first)
			}
			if format != "json" && !bytes.Contains(first, []byte("excluded")) {
				t.Fatalf("omissions invisible in %s/%s", mode, format)
			}
		}
	}
}

func TestSelectionDoesNotMutateOrConcealIncompleteInput(t *testing.T) {
	t.Parallel()
	g := viewFixture(t)
	before, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	opts := render.Options{Format: "json", View: "overview", Types: []string{"requirement", "architecture"}, Relationships: []string{"related", "implemented-by"}}
	if _, err := render.Render(t.Context(), g, opts); err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) || !slices.Equal(opts.Types, []string{"requirement", "architecture"}) || !slices.Equal(opts.Relationships, []string{"related", "implemented-by"}) {
		t.Fatal("view changed the captured graph or caller-owned option slices")
	}
	// Selection cannot turn an inconsistent captured edge into a clean export,
	// even when that source would be hidden by the requested type filter.
	g.OutEdges["docs/a.md"][0].Target = "missing.md"
	if data, err := render.Render(t.Context(), g, render.Options{Types: []string{"future-type"}}); data != nil || err == nil || !strings.Contains(err.Error(), "inconsistent authored edge") {
		t.Fatalf("filter concealed an invalid input graph: %s, %v", data, err)
	}
}

func TestEmptyViewCollectionsAreArrays(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"overview", "bundles"} {
		data, err := render.Render(t.Context(), &graph.Graph{}, render.Options{Format: "json", View: mode})
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"nodes", "edges", "dangling", "unindexed_files", "reserved_files"} {
			if !reflect.DeepEqual(got[key], []any{}) {
				t.Fatalf("%s is not an empty array: %s", key, data)
			}
		}
		view := got["view"].(map[string]any)
		for _, key := range []string{"types", "relationships", "groups", "connections"} {
			if !reflect.DeepEqual(view[key], []any{}) {
				t.Fatalf("view.%s is not an empty array: %s", key, data)
			}
		}
	}
}

func TestExportExternalReferencesFollowsDocumentSelection(t *testing.T) {
	t.Parallel()
	g := viewFixture(t)
	_, before := exportView(t, g, render.Options{})
	if bytes.Contains(before, []byte(`"external_refs"`)) {
		t.Fatal("full export added an empty optional field")
	}
	g.ExternalRefs = []parser.ExternalReference{
		{Document: "docs/a.md", Relation: "verified_by", Path: "tests/check.py", Symbol: "test_a"},
		{Document: "docs/b.md", Relation: "implemented_by", Path: "src/main.go"},
	}
	full, _ := exportView(t, g, render.Options{})
	if full.SchemaVersion != 1 || !slices.Equal(full.ExternalRefs, g.ExternalRefs) ||
		len(full.Nodes) != 3 || len(full.Edges) != 4 || len(full.Dangling) != 1 {
		t.Fatalf("full export: %+v", full)
	}
	focused, data := exportView(t, g, render.Options{Focus: "docs/a.md"})
	if focused.SchemaVersion != 2 || !slices.Equal(focused.ExternalRefs, g.ExternalRefs[:1]) ||
		bytes.Contains(data, []byte("src/main.go")) || len(focused.Nodes) != 1 || focused.Nodes[0].FilePath != "docs/a.md" {
		t.Fatalf("focused export: %s", data)
	}
	_, empty := exportView(t, g, render.Options{Focus: "docs/isolated.md"})
	if bytes.Contains(empty, []byte(`"external_refs"`)) {
		t.Fatal("selection leaked another document's references")
	}
}
