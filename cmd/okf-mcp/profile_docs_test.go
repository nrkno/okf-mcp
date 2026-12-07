package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/parser"
	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

// docFences reads the actual published examples so documentation drift fails tests.
func docFences(t *testing.T, path, language string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var blocks []string
	rest := string(data)
	for {
		_, after, found := strings.Cut(rest, "```"+language+"\n")
		if !found {
			return blocks
		}
		block, remaining, closed := strings.Cut(after, "\n```")
		if !closed {
			t.Fatalf("unclosed %s fence in %s", language, path)
		}
		blocks = append(blocks, block+"\n")
		rest = remaining
	}
}

func TestOKFAuthoringMixedCorpusExample(t *testing.T) {
	root := findModuleRoot(t)
	blocks := docFences(t, filepath.Join(root, "skills/okf-authoring/SKILL.md"), "yaml")
	if len(blocks) != 1 {
		t.Fatalf("expected complete walkthrough profile: %d", len(blocks))
	}
	for _, tc := range []struct {
		name, heading, targetType string
		missing, omitReading      bool
		wantFindings              int
	}{
		{"valid", "Derived from", "anchor", false, false, 0},
		{"alternate heading", "Source goal", "anchor", false, false, 0},
		{"missing required", "Derived from", "anchor", true, false, 1},
		{"nearest unmapped heading", "Notes", "anchor", false, false, 1},
		{"wrong target", "Derived from", "design", false, false, 1},
		{"optional reading absent", "Derived from", "anchor", false, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeProfile(t, dir, blocks[0])
			requirement := "---\ntype: requirement\n---\n# Retry\n## " + tc.heading + "\n"
			if !tc.missing {
				requirement += "- [Goal](goal.md)\n"
			}
			client := "---\ntype: design\n---\n# Client\n## Implements\n- [Retry](retry.md)\n"
			if !tc.omitReading {
				client += "## Further reading\n- [Background](background.md)\n"
			}
			for path, body := range map[string]string{
				"goal.md":  "---\ntype: " + tc.targetType + "\n---\n# Goal\n",
				"retry.md": requirement, "client.md": client,
				"background.md": "---\ntype: Architecture\n---\n# Background\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			srv := newFixtureServer(t, dir, scanner.ScanOptions{})
			defer srv.Close()
			var result map[string]any
			unmarshalText(t, callTool(t, srv, "graph_integrity", map[string]any{"checks": []any{"profile_violations"}}), &result)
			if !boolVal(result["profile_loaded"]) || len(anySlice(result["findings"])) != tc.wantFindings {
				t.Fatalf("integrity: %v", result)
			}
			if tc.wantFindings != 0 {
				finding := anySlice(result["findings"])[0].(map[string]any)
				check, severity := "cardinality_violation", "error"
				if tc.name == "wrong target" {
					check, severity = "profile_violations", "warning"
				}
				if finding["check"] != check || finding["severity"] != severity || finding["source"] != "retry.md" {
					t.Fatalf("unexpected near-miss finding: %v", finding)
				}
			}
			unmarshalText(t, callTool(t, srv, "graph_relationships", map[string]any{"file_path": "client.md", "direction": "outgoing"}), &result)
			edges := anySlice(result["outgoing"])
			wantEdges := 2
			if tc.omitReading {
				wantEdges = 1
			}
			if len(edges) != wantEdges {
				t.Fatalf("edges: %v", edges)
			}
			for _, raw := range edges {
				edge := raw.(map[string]any)
				want := "implements"
				if edge["target"] == "background.md" {
					want = "untyped"
				}
				if edge["type"] != want {
					t.Fatalf("reading/implementation conflated: %v", edge)
				}
			}
		})
	}
}

func TestPublishedProfileExamples(t *testing.T) {
	root := findModuleRoot(t)
	guide := filepath.Join(root, "docs", "okf-profile.md")
	yamlBlocks := docFences(t, guide, "yaml")
	docs := docFences(t, guide, "markdown")
	if len(yamlBlocks) != 1 || len(docs) != 2 {
		t.Fatalf("expected one profile and two documents; got %d, %d", len(yamlBlocks), len(docs))
	}
	// Include the preserved main-branch AOS profile, not only a test vocabulary.
	repoProfile, err := os.ReadFile(filepath.Join(root, ".okf-profile.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	profiles := []struct {
		name string
		yaml string
	}{
		{"guide", yamlBlocks[0]},
		{"repository", string(repoProfile)},
	}
	for _, prof := range profiles {
		t.Run(prof.name, func(t *testing.T) {
			cases := []struct {
				name         string
				anchor       string
				requirement  string
				wantCheck    string
				wantSeverity string
			}{
				{"valid", docs[0], docs[1], "", ""},
				{"missing source", docs[0], strings.ReplaceAll(docs[1], "- [Example anchor](anchor.md)", "No source link."), "cardinality_violation", "error"},
				{"wrong target type", strings.ReplaceAll(docs[0], "type: anchor", "type: design"), docs[1], "profile_violations", "warning"},
				{"nearest heading", docs[0], strings.ReplaceAll(docs[1], "- [Example anchor]", "### Notes\n\n- [Example anchor]"), "cardinality_violation", "error"},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					dir := t.TempDir()
					writeProfile(t, dir, prof.yaml)
					if _, src, err := loadProfile(dir, filepath.Join(dir, ".okf-profile.yaml")); err != nil || src.Kind != "explicit" {
						t.Fatalf("explicit profile: source=%+v err=%v", src, err)
					}
					if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
						t.Fatal(err)
					}
					for path, content := range map[string]string{"anchor.md": tc.anchor, "requirement.md": tc.requirement} {
						if err := os.WriteFile(filepath.Join(dir, "docs", path), []byte(content), 0o644); err != nil {
							t.Fatal(err)
						}
					}
					srv := newFixtureServer(t, dir, scanner.ScanOptions{})
					defer srv.Close()
					var result map[string]any
					unmarshalText(t, callTool(t, srv, "graph_integrity", map[string]any{"checks": []any{"profile_violations"}}), &result)
					if !boolVal(result["profile_loaded"]) {
						t.Fatal("profile did not load")
					}
					findings := anySlice(result["findings"])
					if tc.wantCheck == "" {
						if len(findings) != 0 {
							t.Fatalf("unexpected findings: %v", findings)
						}
						const requirement = "docs/requirement.md"
						var declarations struct{ References []parser.ExternalReference }
						unmarshalText(t, callTool(t, srv, "external_references", map[string]any{"document": requirement}), &declarations)
						want := []parser.ExternalReference{
							{Document: requirement, Relation: "implemented_by", Path: "src/parser.py", Symbol: "parse_document"},
							{Document: requirement, Relation: "verified_by", Path: "tests/test_parser.py"},
						}
						if !slices.Equal(declarations.References, want) {
							t.Fatalf("published requirement declarations: got %+v, want %+v", declarations.References, want)
						}
						for _, query := range []struct {
							path, direction, typ, endpoint, value string
						}{
							{"docs/requirement.md", "outgoing", "derived-from", "target", "docs/anchor.md"},
							{"docs/anchor.md", "incoming", "derives", "source", "docs/requirement.md"},
						} {
							unmarshalText(t, callTool(t, srv, "graph_relationships", map[string]any{"file_path": query.path, "direction": query.direction, "type": query.typ}), &result)
							edges := anySlice(result[query.direction])
							if len(edges) != 1 || edges[0].(map[string]any)[query.endpoint] != query.value {
								t.Fatalf("%s relationship: %v", query.direction, edges)
							}
						}
					} else {
						if len(findings) != 1 {
							t.Fatalf("expected one %s finding: %v", tc.wantCheck, findings)
						}
						finding := findings[0].(map[string]any)
						if finding["check"] != tc.wantCheck || finding["severity"] != tc.wantSeverity {
							t.Fatalf("wrong finding: %v", finding)
						}
					}
					// Graph errors do not manufacture frontmatter errors. The
					// guide's closed vocabulary independently rejects design.
					status := "passed"
					if prof.name == "guide" && tc.name == "wrong target type" {
						status = "violations"
					}
					validation := mcpValidate(t, srv, map[string]any{"type": "doc"}, status)
					if validation.Summary.Errors != 0 {
						t.Fatalf("document validation errors: %+v", validation)
					}
					if status == "violations" {
						graphCLIRequireFinding(t, validation.graphCLIReport, "W3", "design")
					}
				})
			}
		})
	}
	formatProfiles := docFences(t, filepath.Join(root, "docs", "okf-profile-format.md"), "yaml")
	if len(formatProfiles) != 2 {
		t.Fatalf("expected two format-reference profiles, got %d", len(formatProfiles))
	}
	for _, block := range formatProfiles {
		dir := t.TempDir()
		writeProfile(t, dir, block)
		if _, _, err := loadProfile(dir, filepath.Join(dir, ".okf-profile.yaml")); err != nil {
			t.Fatalf("format reference profile: %v", err)
		}
	}
}

func TestPublishedSourceTargetExample(t *testing.T) {
	root := findModuleRoot(t)
	path := filepath.Join(root, "docs", "okf-profile-format.md")
	profiles := docFences(t, path, "yaml")
	docs := docFences(t, path, "markdown")
	if len(profiles) != 2 || len(docs) != 2 {
		t.Fatalf("expected directional profile and two documents: %d profiles, %d documents", len(profiles), len(docs))
	}
	for _, tc := range []struct {
		name, profile, requirement string
		checkedNode                string
		removeLink                 bool
		wantMessages               []string
	}{
		{name: "valid forward and incoming", profile: profiles[0], requirement: docs[0]},
		{
			name: "swapped allow lists still load",
			profile: strings.ReplaceAll(strings.ReplaceAll(profiles[0],
				"allowed_source_types: [requirement]", "allowed_source_types: [anchor]"),
				"allowed_target_types: [anchor]", "allowed_target_types: [requirement]"),
			requirement: docs[0],
			wantMessages: []string{
				`Source type "requirement" is not allowed`,
				`Target type "anchor" is not allowed`,
			},
		},
		{
			name:         "incoming selector checks requirement instead of anchor",
			checkedNode:  "requirement.md",
			profile:      strings.ReplaceAll(profiles[0], "source_type: anchor", "source_type: requirement"),
			requirement:  docs[0],
			wantMessages: []string{`expected at least 1 incoming "derived-from" edges, found 0`},
		},
		{
			name:         "incoming counts forward name not displayed inverse",
			checkedNode:  "anchor.md",
			profile:      strings.ReplaceAll(profiles[0], "relationship: derived-from", "relationship: derives"),
			requirement:  docs[0],
			wantMessages: []string{`expected at least 1 incoming "derives" edges, found 0`},
		},
		{
			name: "missing incoming link at anchor", profile: profiles[0], requirement: docs[0], removeLink: true,
			checkedNode:  "anchor.md",
			wantMessages: []string{`expected at least 1 incoming "derived-from" edges, found 0`},
		},
		{
			name:         "case sensitive source type even with declared alias",
			profile:      strings.Replace(profiles[0], "  - name: requirement\n", "  - name: requirement\n    aliases: [Requirement]\n", 1),
			requirement:  strings.ReplaceAll(docs[0], "type: requirement", "type: Requirement"),
			wantMessages: []string{`Source type "Requirement" is not allowed`},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeProfile(t, dir, tc.profile)
			if _, src, err := loadProfile(dir, filepath.Join(dir, ".okf-profile.yaml")); err != nil || src.Kind != "explicit" {
				t.Fatalf("explicit profile: source=%+v err=%v", src, err)
			}
			requirement := tc.requirement
			if tc.removeLink {
				requirement = strings.ReplaceAll(requirement, "- [Example anchor](anchor.md)", "No source link.")
			}
			for name, content := range map[string]string{"requirement.md": requirement, "anchor.md": docs[1]} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			srv := newFixtureServer(t, dir, scanner.ScanOptions{})
			defer srv.Close()
			var result map[string]any
			// Inverse queries still return the written edge even with swapped
			// constraints; neither querying nor type warnings rewrite that edge.
			if !tc.removeLink {
				for _, query := range []struct{ path, direction, typ, endpoint, value string }{
					{"requirement.md", "outgoing", "derived-from", "target", "anchor.md"},
					{"anchor.md", "incoming", "derives", "source", "requirement.md"},
				} {
					unmarshalText(t, callTool(t, srv, "graph_relationships", map[string]any{"file_path": query.path, "direction": query.direction, "type": query.typ}), &result)
					edges := anySlice(result[query.direction])
					if len(edges) != 1 || edges[0].(map[string]any)[query.endpoint] != query.value {
						t.Fatalf("%s relationship: %v", query.direction, edges)
					}
				}
			}
			unmarshalText(t, callTool(t, srv, "graph_integrity", map[string]any{"checks": []any{"profile_violations"}}), &result)
			if !boolVal(result["profile_loaded"]) {
				t.Fatal("profile did not load")
			}
			findings := anySlice(result["findings"])
			if len(findings) != len(tc.wantMessages) {
				t.Fatalf("expected %d findings: %v", len(tc.wantMessages), findings)
			}
			for i, want := range tc.wantMessages {
				finding := findings[i].(map[string]any)
				check, severity := "profile_violations", "warning"
				if strings.Contains(want, "expected at least") {
					check, severity = "cardinality_violation", "error"
					if finding["source"] != tc.checkedNode {
						t.Fatalf("wrong checked node: %v", finding)
					}
				}
				message, ok := finding["message"].(string)
				if !ok || !strings.Contains(message, want) || finding["check"] != check || finding["severity"] != severity {
					t.Fatalf("wanted %s %s containing %q: %v", check, severity, want, finding)
				}
			}
			validation := mcpValidate(t, srv, map[string]any{"type": "doc"}, "violations")
			if tc.name == "incoming counts forward name not displayed inverse" {
				// Navigation permits this legacy profile, but validation must
				// reject an undeclared canonical rule reference.
				graphCLIRequireFinding(t, validation.graphCLIReport, "PROFILE_INVALID", "derives")
			} else if validation.Summary.Errors != 0 || validation.Summary.Warnings == 0 {
				// These minimal teaching documents omit metadata. Their
				// warnings fail validation independently of graph findings.
				t.Fatalf("expected only document metadata/type warnings: %+v", validation)
			}
		})
	}
}
