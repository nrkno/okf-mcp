package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

type localLinkEdge struct {
	Target  string `json:"target"`
	Type    string `json:"type"`
	Heading string `json:"heading"`
}

func TestValidationLocalLinksCLIAndMCP(t *testing.T) {
	bin := buildBinary(t)
	const source = "## Derived from\n\n[Source](./anchor.md#section)\n"
	anchor := frontmatter("anchor", "Source goal", "The documentation source", []string{"source", "goals"})
	cases := []struct {
		name            string
		body            string
		files           map[string]string
		wantExit        int
		wantCode        string
		wantMessage     string
		wantDangling    string
		wantCardinality bool
		wantTarget      string
		skipLiveGraph   bool
		parseFailure    string
	}{
		{
			name: "existing navigation resources and reserved files",
			body: "# Retry\n\n" +
				"[Action](../action.yml)\n" +
				"[Template](../templates/validate-docs.yml)\n" +
				"[Directory](../templates/)\n" +
				"[Index](./index.md)\n" +
				"[Log](./log.md)\n" +
				"[Repository guidance](../README.md)\n" +
				"[Root filename beginning with dotdot](../..example.md)\n\n" + source,
			files:      map[string]string{"..example.md": "# Unselected repository guidance\n"},
			wantTarget: "docs/anchor.md",
		},
		{
			name:       "concept query and fragment",
			body:       "## Derived from\n\n[Source](./anchor.md?view=source#section)\n",
			wantTarget: "docs/anchor.md",
		},
		{
			name:       "URL decoded concept path",
			body:       "## Derived from\n\n[Source](./source%20goal.md#details)\n",
			files:      map[string]string{"docs/source goal.md": anchor},
			wantTarget: "docs/source goal.md",
		},
		{
			name:       "URL decoded resource path with query and fragment",
			body:       "[Template](../templates/validate%20docs.yml?download=1#examples)\n\n" + source,
			files:      map[string]string{"templates/validate docs.yml": "job: {}\n"},
			wantTarget: "docs/anchor.md",
		},
		{
			name:         "missing resource remains blocking",
			body:         "[Missing template](../templates/missing.yml)\n\n" + source,
			wantExit:     1,
			wantDangling: "../templates/missing.yml",
			wantTarget:   "docs/anchor.md",
		},
		{
			name:         "missing target with fragment remains blocking",
			body:         "[Missing section](./missing.md#section)\n\n" + source,
			wantExit:     1,
			wantDangling: "./missing.md#section",
			wantTarget:   "docs/anchor.md",
		},
		{
			name:         "missing root filename beginning with dotdot remains blocking",
			body:         "[Missing root file](../..example.md)\n\n" + source,
			wantExit:     1,
			wantDangling: "../..example.md",
			wantTarget:   "docs/anchor.md",
		},
		{
			name:            "typed resource cannot satisfy cardinality",
			body:            "## Derived from\n\n[Action](../action.yml)\n",
			wantExit:        1,
			wantDangling:    "../action.yml",
			wantCardinality: true,
		},
		{
			name:            "typed reserved index cannot satisfy cardinality",
			body:            "## Derived from\n\n[Index](./index.md)\n",
			wantExit:        1,
			wantDangling:    "./index.md",
			wantCardinality: true,
		},
		{
			name:            "typed directory cannot satisfy cardinality",
			body:            "## Derived from\n\n[Templates](../templates/)\n",
			wantExit:        1,
			wantDangling:    "../templates/",
			wantCardinality: true,
		},
		{
			name:            "typed repository guidance cannot satisfy cardinality",
			body:            "## Derived from\n\n[Guidance](../README.md)\n",
			wantExit:        1,
			wantDangling:    "../README.md",
			wantCardinality: true,
		},
		{
			name:            "typed concept outside selected corpus cannot satisfy cardinality",
			body:            "## Derived from\n\n[Outside source](../outside.md)\n",
			files:           map[string]string{"outside.md": anchor},
			wantExit:        1,
			wantDangling:    "../outside.md",
			wantCardinality: true,
			// Interactive graph tools index the server root, while both
			// validation requests explicitly select docs/. Their scopes differ.
			skipLiveGraph: true,
		},
		{
			name:         "selected malformed Markdown is still validated",
			body:         "[Draft](./bad.md)\n\n" + source,
			files:        map[string]string{"docs/bad.md": "---\ntype: [\n---\n"},
			wantExit:     1,
			wantCode:     "E2",
			wantMessage:  "invalid YAML frontmatter",
			parseFailure: "docs/bad.md",
			wantTarget:   "docs/anchor.md",
		},
		{
			name:        "selected Markdown without type is still validated",
			body:        "[Draft](./bad.md)\n\n" + source,
			files:       map[string]string{"docs/bad.md": "---\ntitle: Draft\n---\n# Draft\n"},
			wantExit:    1,
			wantCode:    "E2",
			wantMessage: "missing type",
			wantTarget:  "docs/anchor.md",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := graphCLIFixture(t)
			graphCLIWrite(t, dir, "action.yml", "name: Validate documentation\n")
			graphCLIWrite(t, dir, "templates/validate-docs.yml", "job: {}\n")
			for path, content := range tc.files {
				graphCLIWrite(t, dir, path, content)
			}
			graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement(tc.body))
			srv := newFixtureServer(t, dir, scanner.ScanOptions{})
			defer srv.Close()
			for _, mode := range []struct{ cli, mcp string }{
				{cli: "--validate", mcp: "all"},
				{cli: "--validate-graph", mcp: "graph"},
			} {
				t.Run(mode.mcp, func(t *testing.T) {
					cliReport, exit := graphCLIRunMode(t, bin, dir, mode.cli)
					if exit != tc.wantExit {
						t.Fatalf("CLI exit=%d, want %d: %+v", exit, tc.wantExit, cliReport)
					}
					wantStatus := "passed"
					if tc.wantExit != 0 {
						wantStatus = "violations"
					}
					wire := mcpValidate(t, srv, map[string]any{"type": mode.mcp, "path": "docs"}, wantStatus)
					if !reflect.DeepEqual(cliReport, wire.graphCLIReport) {
						t.Fatalf("CLI and MCP reports differ:\nCLI: %+v\nMCP: %+v", cliReport, wire.graphCLIReport)
					}
					if tc.wantDangling != "" {
						found := false
						for _, finding := range cliReport.Findings {
							if finding.Code == "dangling" && finding.Target == tc.wantDangling && finding.Blocking {
								found = true
							}
						}
						if !found {
							t.Errorf("missing blocking dangling finding for %q: %+v", tc.wantDangling, cliReport.Findings)
						}
					}
					if tc.wantCardinality {
						graphCLIRequireFinding(t, cliReport, "cardinality_violation", "requirement-has-source")
					}
					if tc.wantCode != "" {
						graphCLIRequireFinding(t, cliReport, tc.wantCode, tc.wantMessage)
						if cliReport.Summary.Files != 5 || cliReport.Summary.Documents != 3 {
							t.Errorf("malformed selected Markdown disappeared from inventory: %+v", cliReport.Summary)
						}
					}
				})
			}
			if tc.skipLiveGraph {
				return
			}
			args := map[string]any{"file_path": "docs/retry.md", "direction": "outgoing"}
			result := callTool(t, srv, "graph_relationships", args)
			if tc.parseFailure != "" {
				if !result.IsError || !strings.Contains(getTextContent(t, result), tc.parseFailure) {
					t.Fatalf("expected incomplete graph naming %s: %s", tc.parseFailure, getTextContent(t, result))
				}
				// Repair the parse failure without turning the draft into a concept.
				graphCLIWrite(t, dir, tc.parseFailure, "# Plain draft\n")
				result = callTool(t, srv, "graph_relationships", args)
			}
			if result.IsError {
				t.Fatalf("graph_relationships failed: %s", getTextContent(t, result))
			}
			var edges struct {
				Outgoing []localLinkEdge `json:"outgoing"`
			}
			unmarshalText(t, result, &edges)
			if tc.wantTarget == "" {
				if len(edges.Outgoing) != 0 {
					t.Fatalf("non-concept links created semantic edges: %+v", edges.Outgoing)
				}
				return
			}
			want := []localLinkEdge{{Target: tc.wantTarget, Type: "derived-from", Heading: "Derived from"}}
			if !reflect.DeepEqual(edges.Outgoing, want) {
				t.Fatalf("only the concept relationship should be an edge: got %+v, want %+v", edges.Outgoing, want)
			}
		})
	}
}
