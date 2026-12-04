package scanner

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestIgnorePatterns(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	data := "# comments\r\n/README.md\r\n/vendor/\ncache/\n**/*.draft.md\n/tests/matrix-?.md\nassets/[ab].md\n/one/**\n"
	if err := os.WriteFile(filepath.Join(root, IgnoreFilename), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	policy, err := LoadIgnore(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		dir  bool
		want bool
	}{
		{"README.md", false, true}, {"docs/README.md", false, false},
		{"vendor", true, true}, {"vendor", false, false}, {"vendor/doc.md", false, true},
		{"docs/vendor/doc.md", false, false}, {"nested/cache/doc.md", false, true},
		{"a.draft.md", false, true}, {"docs/a.draft.md", false, true}, {"docs/a.md", false, false},
		{"tests/matrix-1.md", false, true}, {"tests/matrix-12.md", false, false},
		{"assets/a.md", false, true}, {"assets/c.md", false, false},
		{"one", true, false}, {"one/nested/doc.md", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := policy.Matches(filepath.Join(root, filepath.FromSlash(tc.name)), tc.dir)
			if err != nil || got != tc.want {
				t.Fatalf("matched=%v, want %v, err=%v", got, tc.want, err)
			}
		})
	}
	if policy.File() != IgnoreFilename || policy.Digest() == "" || policy.Unchanged() != nil {
		t.Fatal("policy capture not established")
	}
}

func TestIgnoreRejectsUnsupportedRules(t *testing.T) {
	t.Parallel()
	for _, pattern := range []string{"!keep.md", "a/**b.md", "a/[broken", "../outside", "a//b", "\\#literal", "/", "a\x00b"} {
		t.Run(pattern, func(t *testing.T) {
			if _, err := parseIgnore([]byte(pattern)); err == nil {
				t.Fatal("invalid pattern accepted")
			}
		})
	}
}

func TestIgnoreCaptureChanges(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"appeared", "removed", "bytes changed", "same bytes replaced", "symlink"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			name := filepath.Join(root, IgnoreFilename)
			if kind != "appeared" {
				if err := os.WriteFile(name, []byte("README.md\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			p, err := LoadIgnore(root)
			if err != nil || p.Unchanged() != nil {
				t.Fatalf("initial capture: %v", err)
			}
			switch kind {
			case "appeared", "bytes changed":
				if err := os.WriteFile(name, []byte("CHANGELOG\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				if kind == "bytes changed" {
					if err := os.Chtimes(name, p.info.ModTime(), p.info.ModTime()); err != nil {
						t.Fatal(err)
					}
				}
			case "removed":
				if err := os.Remove(name); err != nil {
					t.Fatal(err)
				}
			case "same bytes replaced", "symlink":
				other := filepath.Join(root, "other")
				if err := os.Rename(name, other); err != nil {
					t.Fatal(err)
				}
				if kind == "symlink" {
					if runtime.GOOS == "windows" {
						t.Skip("symlink privileges")
					}
					if err := os.Symlink(other, name); err != nil {
						t.Fatal(err)
					}
				} else if err := os.WriteFile(name, []byte("README.md\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := p.Unchanged(); err == nil {
				t.Fatal("policy change was accepted")
			}
		})
	}
}
