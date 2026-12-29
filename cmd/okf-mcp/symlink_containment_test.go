package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

// outsideMarker appears in every value that exists only outside the scan root.
const outsideMarker = "OUTSIDE"

func containmentDoc(marker string) string {
	return frontmatter("Guide", marker+" title", marker+" description", []string{strings.ToLower(marker)}) +
		"\n" + marker + " body\n\n## Related\n\n[Peer](/docs/peer.md) [Gone](/docs/" + marker + "-gone.md)\n"
}

func containmentLog(marker string) string {
	return "---\ntype: Log\ntitle: " + marker + "\n---\n\n## 2026-01-01\n\n**Update**: `" + marker + "` — " + marker + " detail\n"
}

func containmentLink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

// TestOutsideLinksNeverServed drives every navigation tool against documents,
// reserved files and a profile that are links to files outside the scan root (I-32).
func TestOutsideLinksNeverServed(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	graphCLIWrite(t, dir, "docs/peer.md", frontmatter("Guide", "Peer", "Peer", []string{"peer"})+"\n[Linked](/docs/link.md)\n")
	graphCLIWrite(t, dir, "log.md", containmentLog("INSIDE"))
	graphCLIWrite(t, outside, "doc.md", containmentDoc(outsideMarker))
	graphCLIWrite(t, outside, "log.md", containmentLog(outsideMarker))
	graphCLIWrite(t, outside, "index.md", "---\ntype: "+outsideMarker+"\n---\n")
	graphCLIWrite(t, outside, "profile.yaml", "name: "+outsideMarker+"\nversion: \"1.0\"\nrelationships:\n  - name: "+outsideMarker+"-rel\n    heading_aliases: [Linked]\n    inverse: inv\n")
	containmentLink(t, filepath.Join(outside, "doc.md"), filepath.Join(dir, "docs", "link.md"))
	containmentLink(t, filepath.Join(outside, "log.md"), filepath.Join(dir, "docs", "log.md"))
	containmentLink(t, filepath.Join(outside, "index.md"), filepath.Join(dir, "docs", "index.md"))
	containmentLink(t, filepath.Join(outside, "profile.yaml"), filepath.Join(dir, ".okf-profile.yaml"))

	if _, src, err := loadProfile(dir, ""); err != nil || src.Kind != "default" {
		t.Errorf("outside profile was loaded: %+v, %v", src, err)
	}
	if _, src, err := loadProfile(dir, filepath.Join(outside, "profile.yaml")); err != nil || src.Kind != "explicit" {
		t.Errorf("operator-selected outside profile must still load: %+v, %v", src, err)
	}

	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()
	const linked = "docs/link.md"
	for _, call := range []struct {
		tool string
		args map[string]any
		want string // expected inside evidence; empty when the tool must report an error
	}{
		{"list_tags", nil, `["peer"]`},
		{"list_docs", nil, "docs/peer.md"},
		{"get_doc", map[string]any{"topic": "outside"}, ""},
		{"get_index", nil, "docs/peer.md"},
		{"get_index", map[string]any{"path": linked}, ""},
		{"get_log", nil, "INSIDE detail"},
		{"graph_search", map[string]any{"topic": "outside"}, "docs/peer.md"},
		{"graph_concept", map[string]any{"file_path": linked}, ""},
		{"graph_relationships", map[string]any{"file_path": linked}, `{"incoming":null,"outgoing":null}`},
		{"graph_trace", map[string]any{"file_path": linked}, ""},
		{"graph_context", map[string]any{"file_path": linked}, ""},
		{"graph_context", map[string]any{"file_path": "docs/peer.md"}, "docs/peer.md"},
		{"graph_integrity", nil, "/docs/link.md"}, // the authored link is dangling
		{"external_references", nil, ""},
		{"validate_doc", nil, ""},
	} {
		result := callTool(t, srv, call.tool, call.args)
		text := getTextContent(t, result)
		if strings.Contains(text, outsideMarker) || strings.Contains(text, outside) {
			t.Errorf("%s %v exposed outside content or location: %s", call.tool, call.args, text)
		}
		if result.IsError != (call.want == "") || !strings.Contains(text, call.want) {
			t.Errorf("%s %v: isError=%v, want evidence %q: %s", call.tool, call.args, result.IsError, call.want, text)
		}
	}
	index := getTextContent(t, callTool(t, srv, "get_index", nil))
	if strings.Contains(index, "docs/log.md") || strings.Contains(index, "docs/index.md") || strings.Contains(index, linked) {
		t.Errorf("outside links listed in the tree: %s", index)
	}
}

// TestInsideLinksStillServed preserves navigation through links whose real
// location is inside a root that is itself below a symbolic link.
func TestInsideLinksStillServed(t *testing.T) {
	base := t.TempDir()
	graphCLIWrite(t, base, "real/repo/source/guide.md", containmentDoc("INSIDE"))
	graphCLIWrite(t, base, "real/repo/source/history.txt", containmentLog("INSIDE"))
	graphCLIWrite(t, base, "real/repo/docs/index.md", "# Docs\n")
	containmentLink(t, "real", filepath.Join(base, "alias"))
	dir := filepath.Join(base, "alias", "repo")
	containmentLink(t, filepath.Join("..", "source", "guide.md"), filepath.Join(dir, "docs", "relative.md"))
	containmentLink(t, filepath.Join(dir, "source", "guide.md"), filepath.Join(dir, "docs", "absolute.md"))
	containmentLink(t, filepath.Join("..", "source", "history.txt"), filepath.Join(dir, "docs", "log.md"))

	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()
	list := getTextContent(t, callTool(t, srv, "list_docs", nil))
	for _, path := range []string{"docs/relative.md", "docs/absolute.md", "source/guide.md"} {
		if !strings.Contains(list, path) {
			t.Errorf("%s missing: %s", path, list)
		}
	}
	// Equal scores: the alphabetically first path, an absolute link, wins (I-6).
	doc := getTextContent(t, callTool(t, srv, "get_doc", map[string]any{"topic": "inside"}))
	if !strings.Contains(doc, `"file_path":"docs/absolute.md"`) || !strings.Contains(doc, "INSIDE body") {
		t.Errorf("inside link was not served: %s", doc)
	}
	if log := getTextContent(t, callTool(t, srv, "get_log", nil)); !strings.Contains(log, "INSIDE detail") {
		t.Errorf("inside log link was not served: %s", log)
	}
}

// TestLiveReadContainment swaps regular files for outside links while get_doc and
// get_log run, so some swaps land between indexing and the live read.
func TestLiveReadContainment(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	stage := t.TempDir()
	names := []string{"doc.md", "log.md"}
	for name, body := range map[string]func(string) string{"doc.md": containmentDoc, "log.md": containmentLog} {
		graphCLIWrite(t, dir, name, body("INSIDE"))
		graphCLIWrite(t, outside, name, body(outsideMarker))
	}
	containmentLink(t, outside, filepath.Join(stage, "probe"))

	srv := newFixtureServer(t, dir, scanner.ScanOptions{})
	defer srv.Close()
	stop, done := make(chan struct{}), make(chan error, 1)
	go func() {
		swap := func() error {
			for _, name := range names {
				staged := filepath.Join(stage, name)
				if err := os.Symlink(filepath.Join(outside, name), staged); err != nil {
					return err
				}
				if err := os.Rename(staged, filepath.Join(dir, name)); err != nil {
					return err
				}
			}
			for _, name := range names {
				staged := filepath.Join(stage, name)
				body := containmentDoc("INSIDE")
				if name == "log.md" {
					body = containmentLog("INSIDE")
				}
				if err := os.WriteFile(staged, []byte(body), 0o644); err != nil {
					return err
				}
				if err := os.Rename(staged, filepath.Join(dir, name)); err != nil {
					return err
				}
			}
			return nil
		}
		for {
			select {
			case <-stop:
				done <- nil
				return
			default:
				if err := swap(); err != nil {
					done <- err
					return
				}
			}
		}
	}()

	served := 0
	for range 300 {
		doc := getTextContent(t, callTool(t, srv, "get_doc", map[string]any{"topic": "inside"}))
		log := getTextContent(t, callTool(t, srv, "get_log", nil))
		if strings.Contains(doc+log, outsideMarker) || strings.Contains(doc+log, outside) {
			t.Errorf("live read exposed outside content: %s %s", doc, log)
			break
		}
		if json.Valid([]byte(doc)) {
			served++
		}
	}
	close(stop)
	if err := <-done; err != nil {
		t.Skipf("cannot replace files atomically here: %v", err)
	}
	if served == 0 {
		t.Error("inside document was never served; the race was not exercised")
	}
}
