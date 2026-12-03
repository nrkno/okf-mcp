package scanner_test

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

func TestScanAll_StrictSymlinkScope(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks requires additional privileges on Windows")
	}
	for _, tc := range []struct {
		name, linkName, targetKind string
		wantError                  bool
	}{
		{"unrelated file", "alias.cfg", "file", false},
		{"external file", "alias.cfg", "external file", false},
		{"dangling non-Markdown link", "alias.cfg", "missing", false},
		{"non-Markdown alias of Markdown", "alias.cfg", "markdown", false},
		{"Markdown alias of non-Markdown", "alias.md", "file", true},
		{"dangling Markdown link", "alias.md", "missing", true},
		{"reserved index", "index.md", "file", true},
		{"reserved log", "log.md", "file", true},
		{"directory link", "linked", "directory", true},
		{"external directory link", "linked", "external directory", true},
		{"directory with non-Markdown extension", "linked.cfg", "directory", true},
		{"cyclic link", "alias.cfg", "cycle", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			outside := t.TempDir()
			note := filepath.Join(root, "note.md")
			if err := os.WriteFile(note, []byte("# Note\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(root, tc.linkName)
			var target string
			switch tc.targetKind {
			case "file", "external file":
				target = filepath.Join(root, "source.cfg")
				if tc.targetKind == "external file" {
					target = filepath.Join(outside, "source.cfg")
				}
				if err := os.WriteFile(target, []byte("config\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "missing":
				target = filepath.Join(root, "absent")
			case "markdown":
				target = note
			case "directory", "external directory":
				target = filepath.Join(root, "actual")
				if tc.targetKind == "external directory" {
					target = outside
				}
				if err := os.MkdirAll(target, 0o755); err != nil {
					t.Fatal(err)
				}
			case "cycle":
				target = link
			}
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			got, err := scanner.ScanAll(root, scanner.ScanOptions{RequireRegular: true, EnableHidden: true})
			if tc.wantError {
				if err == nil || !strings.Contains(err.Error(), "symbolic link") || !strings.Contains(err.Error(), link) {
					t.Fatalf("expected explicit symbolic link error for %s, got %v", link, err)
				}
				if len(got.Docs)+len(got.Reserved) != 0 {
					t.Fatalf("failed scan returned a partial inventory: %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unrelated symlink must not block inventory: %v", err)
			}
			if !reflect.DeepEqual(got.Docs, []string{note}) || len(got.Reserved) != 0 {
				t.Fatalf("symlink entered the Markdown inventory: %+v", got)
			}
		})
	}
}
