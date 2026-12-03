package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type renderViewCounts struct {
	Concepts      int `json:"concepts"`
	Relationships int `json:"relationships"`
	Dangling      int `json:"dangling"`
}

// Decode the view schema independently of the production projection structs.
type renderViewExport struct {
	renderCLIExport
	View struct {
		Mode          string           `json:"mode"`
		Types         []string         `json:"types"`
		Relationships []string         `json:"relationships"`
		Focus         string           `json:"focus"`
		Depth         int              `json:"depth"`
		Original      renderViewCounts `json:"original"`
		Included      renderViewCounts `json:"included"`
		Excluded      renderViewCounts `json:"excluded"`
		Groups        []struct {
			ID      string   `json:"id"`
			Key     string   `json:"key"`
			Members []string `json:"members"`
		} `json:"groups"`
		Connections []struct {
			Source string `json:"source"`
			Target string `json:"target"`
			Type   string `json:"type"`
			Count  int    `json:"count"`
		} `json:"connections"`
	} `json:"view"`
}

func readRenderView(t *testing.T, data string) renderViewExport {
	t.Helper()
	var result renderViewExport
	if err := json.Unmarshal([]byte(data), &result); err != nil {
		t.Fatalf("decode view: %v\n%s", err, data)
	}
	if result.SchemaVersion != 2 || result.View.Mode == "" {
		t.Fatalf("selected export must explicitly identify its view schema: %s", data)
	}
	included := renderViewCounts{len(result.Nodes), len(result.Edges), len(result.Dangling)}
	if result.View.Included != included {
		t.Fatalf("included counts do not describe exported facts: %s", data)
	}
	original, excluded := result.View.Original, result.View.Excluded
	if original != (renderViewCounts{included.Concepts + excluded.Concepts, included.Relationships + excluded.Relationships, included.Dangling + excluded.Dangling}) {
		t.Fatalf("selection counts do not reconcile: %s", data)
	}
	return result
}

func TestCLI_RenderViews(t *testing.T) {
	bin := buildBinary(t)
	dir := graphCLIFixture(t)
	graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement("## Derived from\n\n[First](/docs/anchor.md)\n[Again](/docs/anchor.md)\n[Missing](/docs/missing.md)\n\n## Navigation\n\n[Other](/docs/other.md)\n"))
	graphCLIWrite(t, dir, "docs/other.md", frontmatter("requirement", "Other requirement", "Another requirement", nil)+"## Derived from\n\n[Source](/docs/anchor.md)\n")
	graphCLIWrite(t, dir, "other/isolated.md", frontmatter("new-type", "Isolated", "A newly introduced concept type", nil))
	full, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=json")
	if exit != 0 {
		t.Fatalf("full export failed: %d %s", exit, diagnostic)
	}
	baseline := renderCLIRead(t, full)
	if len(baseline.Nodes) != 4 || len(baseline.Edges) != 4 || len(baseline.Dangling) != 1 {
		t.Fatalf("unexpected fixture: %s", full)
	}
	for _, tc := range []struct {
		name   string
		args   []string
		mode   string
		counts renderViewCounts
		groups int
	}{
		{"semantic preserves isolated concepts", []string{"--render-view=semantic"}, "semantic", renderViewCounts{4, 3, 1}, 0},
		{"type filter never invents dangling", []string{"--render-type=requirement"}, "full", renderViewCounts{2, 1, 1}, 0},
		{"repeat and comma selectors", []string{"--render-type=anchor, requirement", "--render-type=anchor", "--render-relationship=derived-from"}, "full", renderViewCounts{3, 3, 1}, 0},
		{"profile vocabulary may be unused", []string{"--render-type=future-record"}, "full", renderViewCounts{}, 0},
		{"observed future type remains inspectable", []string{"--render-type=new-type"}, "full", renderViewCounts{1, 0, 0}, 0},
		{"overview keeps original duplicate provenance", []string{"--render-view=overview"}, "overview", renderViewCounts{4, 4, 1}, 3},
		{"bundles aggregate selected concepts", []string{"--render-view=bundles"}, "bundles", renderViewCounts{4, 4, 1}, 2},
		{"focus includes incoming neighbors", []string{"--render-focus=docs/anchor.md"}, "focused", renderViewCounts{3, 4, 1}, 0},
		{"focus zero shows only center", []string{"--render-focus=./docs/anchor.md", "--render-depth=0"}, "focused", renderViewCounts{1, 0, 0}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"--render", "--render-format=json"}, tc.args...)
			out, diagnostic, exit := renderCLIRun(t, bin, dir, args...)
			if exit != 0 {
				t.Fatalf("view failed: %d %s", exit, diagnostic)
			}
			got := readRenderView(t, out)
			if got.View.Mode != tc.mode || got.View.Included != tc.counts || got.View.Original != (renderViewCounts{4, 4, 1}) {
				t.Fatalf("wrong view selection: %s", out)
			}
			if got.InputSHA256 != baseline.InputSHA256 {
				t.Error("display filtering must not change the captured-input fingerprint")
			}
			if tc.groups > 0 {
				if len(got.View.Groups) != tc.groups {
					t.Fatalf("wrong aggregate count: %s", out)
				}
				members, occurrences := 0, 0
				for _, group := range got.View.Groups {
					members += len(group.Members)
				}
				for _, edge := range got.View.Connections {
					occurrences += edge.Count
				}
				if members != len(got.Nodes) || occurrences != len(got.Edges) {
					t.Fatalf("aggregation lost concepts or authored occurrences: %s", out)
				}
			}
			if tc.mode == "focused" && tc.counts.Concepts == 3 && got.View.Depth != 1 {
				t.Error("CLI focus must default to depth 1")
			}
		})
	}

	t.Run("new view works in every format", func(t *testing.T) {
		for _, tc := range []struct{ format, prefix string }{
			{"mermaid", "flowchart TD"}, {"dot", "digraph okf"}, {"text", "OKF document graph"}, {"html", "<!doctype html>"},
		} {
			t.Run(tc.format, func(t *testing.T) {
				out, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format="+tc.format, "--render-view=overview")
				if exit != 0 || !strings.HasPrefix(out, tc.prefix) {
					t.Fatalf("view format failed: %d %s\n%.500s", exit, diagnostic, out)
				}
				if strings.Contains(out, "okf-mcp: ") {
					t.Error("CLI diagnostic contaminated the artifact")
				}
			})
		}
	})

	t.Run("explicit full remains legacy JSON", func(t *testing.T) {
		out, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=json", "--render-view=full")
		if exit != 0 || out != full {
			t.Fatalf("explicit full changed legacy export: %d %s\n%s", exit, diagnostic, out)
		}
	})

	t.Run("all view flags require rendering and invalid selections fail", func(t *testing.T) {
		for _, args := range [][]string{
			{"--render-view=overview"}, {"--render-type=anchor"}, {"--render-relationship=derived-from"},
			{"--render-focus=docs/anchor.md"}, {"--render-depth=1"},
			{"--render", "--render-view=typo"}, {"--render", "--render-view=focused"},
			{"--render", "--render-view=bundles", "--render-focus=docs/anchor.md"},
			{"--render", "--render-depth=1"}, {"--render", "--render-focus=docs/anchor.md", "--render-depth=-1"},
			{"--render", "--render-focus=docs/anchor.md", "--render-depth=21"},
			{"--render", "--render-focus=docs/absent.md"},
			{"--render", "--render-type=Anchor"}, {"--render", "--render-relationship=Derived from"},
			{"--render", "--render-type="}, {"--render", "--render-type=anchor,,requirement"},
			{"--render", "--render-type=anchor", "--render-focus=docs/retry.md"},
		} {
			t.Run(strings.Join(args, " "), func(t *testing.T) {
				out, diagnostic, exit := renderCLIRun(t, bin, dir, args...)
				if exit != 2 || out != "" || diagnostic == "" {
					t.Fatalf("invalid selection must fail without an artifact: exit=%d stderr=%s stdout=%s", exit, diagnostic, out)
				}
			})
		}
	})

	t.Run("semantic view requires a profile", func(t *testing.T) {
		withoutProfile := t.TempDir()
		graphCLIWrite(t, withoutProfile, "note.md", frontmatter("note", "Note", "A concept", nil))
		out, diagnostic, exit := renderCLIRun(t, bin, withoutProfile, "--render", "--render-view=semantic")
		if exit != 2 || out != "" || !strings.Contains(diagnostic, "profile") {
			t.Fatalf("semantic fallback would hide absent classification: %d %s %s", exit, diagnostic, out)
		}
	})

	t.Run("capture errors remain errors even outside a selected type", func(t *testing.T) {
		bad := graphCLIFixture(t)
		graphCLIWrite(t, bad, "docs/malformed.md", "---\ntype: [\n---\n")
		out, diagnostic, exit := renderCLIRun(t, bin, bad, "--render", "--render-type=anchor")
		if exit != 2 || out != "" || diagnostic == "" {
			t.Fatalf("filter must not bypass complete capture: %d %s %s", exit, diagnostic, out)
		}
	})

	t.Run("HTML is generated by the executable and contains selected facts only", func(t *testing.T) {
		out, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=html", "--render-type=anchor")
		if exit != 0 || !strings.HasPrefix(out, "<!doctype html>") {
			t.Fatalf("HTML export failed: %d %s", exit, diagnostic)
		}
		if !strings.Contains(out, "docs/anchor.md") || strings.Contains(out, `"file_path":"docs/retry.md"`) {
			t.Fatal("HTML dataset did not respect the CLI selection")
		}
		if err := os.WriteFile(filepath.Join(t.ArtifactDir(), "selected.html"), []byte(out), 0o600); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("repeated selectors are order independent", func(t *testing.T) {
		outputs := make([]string, 2)
		for i, types := range [][]string{{"anchor", "requirement"}, {"requirement", "anchor", "anchor"}} {
			args := []string{"--render", "--render-format=json"}
			for _, typ := range types {
				args = append(args, "--render-type="+typ)
			}
			out, diagnostic, exit := renderCLIRun(t, bin, dir, args...)
			if exit != 0 {
				t.Fatalf("repeated selectors failed: %d %s", exit, diagnostic)
			}
			got := readRenderView(t, out)
			if !slices.Equal(got.View.Types, []string{"anchor", "requirement"}) {
				t.Fatalf("selectors not canonicalized: %s", out)
			}
			outputs[i] = out
		}
		if outputs[0] != outputs[1] {
			t.Fatal("equivalent type selections must produce identical artifacts")
		}
	})
}
