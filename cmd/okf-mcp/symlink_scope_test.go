package main

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

func TestStrictSymlinkScopeCLIAndMCP(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks requires additional privileges on Windows")
	}
	bin := buildBinary(t)
	fixture := func(t *testing.T) string {
		t.Helper()
		dir := graphCLIFixture(t)
		// The original fixture deliberately has non-OKF root guidance.
		// Remove it so whole-repository validation has a clean baseline.
		if err := os.Remove(filepath.Join(dir, "README.md")); err != nil {
			t.Fatal(err)
		}
		graphCLIWrite(t, dir, "config/source.cfg", "config\n")
		graphCLIWrite(t, dir, "build/regular.cfg", "config\n")
		return dir
	}
	link := func(t *testing.T, dir, name, target string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("unrelated links do not change complete corpus", func(t *testing.T) {
		dir := fixture(t)
		srv := newFixtureServer(t, dir, scanner.ScanOptions{EnableHidden: true})
		defer srv.Close()

		baseline, exit := graphCLIRun(t, bin, dir, "--path=.", "--enable-hidden", "--require-profile")
		if exit != 0 || !baseline.Complete || baseline.Summary.Files != 4 {
			t.Fatalf("clean root validation: exit=%d, report=%+v", exit, baseline)
		}
		before, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=json", "--enable-hidden", "--require-profile")
		if exit != 0 {
			t.Fatalf("clean root export: exit=%d, stderr=%s", exit, diagnostic)
		}
		original := renderCLIRead(t, before)
		if len(original.Nodes) != 2 || len(original.Edges) != 1 || !original.ProfileLoaded {
			t.Fatalf("unexpected baseline graph: %+v", original)
		}

		link(t, dir, "build/alias.cfg", "../config/source.cfg")
		link(t, dir, "build/dangling.cfg", "../config/absent.cfg")
		outside := t.TempDir()
		graphCLIWrite(t, outside, "external.cfg", "external config\n")
		link(t, dir, "build/external.cfg", filepath.Join(outside, "external.cfg"))

		for _, mode := range []struct{ cli, mcp string }{
			{"--validate", "all"},
			{"--validate-docs", "doc"},
			{"--validate-graph", "graph"},
		} {
			t.Run(mode.mcp, func(t *testing.T) {
				report, exit := graphCLIRunMode(t, bin, dir, mode.cli, "--path=.", "--enable-hidden", "--require-profile")
				if exit != 0 || !report.Complete || report.Summary.Files != 4 || report.Summary.Blocking != 0 {
					t.Fatalf("unrelated links blocked root validation: exit=%d, report=%+v", exit, report)
				}
				args := map[string]any{"require_profile": true}
				if mode.mcp != "all" {
					args["type"] = mode.mcp
				}
				// The default MCP call must validate the whole repository.
				wire := mcpValidate(t, srv, args, "passed")
				if !reflect.DeepEqual(report, wire.graphCLIReport) {
					t.Fatalf("CLI and MCP reports differ:\nCLI: %+v\nMCP: %+v", report, wire.graphCLIReport)
				}
				if mode.mcp == "all" && !reflect.DeepEqual(baseline, report) {
					t.Fatalf("unrelated links changed validation results: %+v", report)
				}
			})
		}
		after, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=json", "--enable-hidden", "--require-profile")
		if exit != 0 || after != before {
			t.Fatalf("unrelated links changed root export: exit=%d, stderr=%s, stdout=%s", exit, diagnostic, after)
		}
	})

	for _, tc := range []struct {
		name, message string
		setup         func(*testing.T, string)
	}{
		{"Markdown link", "symbolic link in validation scope", func(t *testing.T, dir string) {
			link(t, dir, "docs/alias.md", "../config/source.cfg")
		}},
		{"directory link", "symbolic link in validation scope", func(t *testing.T, dir string) {
			link(t, dir, "build/linked", "../docs")
		}},
		{"selected profile link", "not a symlink or device", func(t *testing.T, dir string) {
			if err := os.Rename(filepath.Join(dir, ".okf-profile.yaml"), filepath.Join(dir, "config/profile.yaml")); err != nil {
				t.Fatal(err)
			}
			link(t, dir, ".okf-profile.yaml", "config/profile.yaml")
		}},
		{"referenced resource link", "symbolic link in resource path", func(t *testing.T, dir string) {
			link(t, dir, "build/alias.cfg", "../config/source.cfg")
			graphCLIWrite(t, dir, "docs/retry.md", graphCLIRequirement(
				"## Navigation\n\n[Config](/build/alias.cfg)\n\n## Derived from\n\n[Source](/docs/anchor.md)\n"))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fixture(t)
			srv := newFixtureServer(t, dir, scanner.ScanOptions{EnableHidden: true})
			defer srv.Close()
			tc.setup(t, dir)
			report, exit := graphCLIRun(t, bin, dir, "--path=.", "--enable-hidden", "--require-profile")
			if exit != 2 || report.Complete {
				t.Fatalf("unsafe input must fail closed: exit=%d, report=%+v", exit, report)
			}
			graphCLIRequireFinding(t, report, "INCOMPLETE", tc.message)
			wire := mcpValidate(t, srv, map[string]any{"require_profile": true}, "incomplete")
			graphCLIRequireFinding(t, wire.graphCLIReport, "INCOMPLETE", tc.message)
			out, diagnostic, exit := renderCLIRun(t, bin, dir, "--render", "--render-format=json", "--enable-hidden", "--require-profile")
			if exit != 2 || out != "" || !strings.Contains(diagnostic, tc.message) {
				t.Fatalf("unsafe input must prevent graph export: exit=%d, stdout=%q, stderr=%q", exit, out, diagnostic)
			}
		})
	}
}
