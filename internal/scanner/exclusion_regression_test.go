package scanner

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestDependencyDirectoryRegression(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks require additional privileges on Windows")
	}
	root := t.TempDir()
	write := func(name string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("# note\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/note.md")
	write("node_modules/pkg/README.md")
	write("nested/node_modules/pkg/README.md")
	if err := os.Symlink(".", filepath.Join(root, "node_modules", "node_modules")); err != nil {
		t.Fatal(err)
	}
	for _, strict := range []bool{false, true} {
		got, err := ScanAll(root, ScanOptions{EnableHidden: true, RequireRegular: strict})
		if err != nil || !reflect.DeepEqual(got.Docs, []string{filepath.Join(root, "docs/note.md")}) {
			t.Errorf("strict=%v: dependency tree entered documentation scan: %+v, %v", strict, got, err)
		}
	}
}

func TestExcludedDirectoryPolicy(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"docs/note.md", "nested/generated/README.md", "nested/generated-other/keep.md", "node_modules/README.md"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("# note\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, strict := range []bool{false, true} {
		got, err := ScanAll(root, ScanOptions{EnableHidden: true, RequireRegular: strict, ExcludeDirs: []string{"generated"}})
		wantDocs := []string{filepath.Join(root, "docs/note.md"), filepath.Join(root, "nested/generated-other/keep.md")}
		wantExcluded := []string{filepath.Join(root, "nested/generated"), filepath.Join(root, "node_modules")}
		if err != nil || !reflect.DeepEqual(got.Docs, wantDocs) || !reflect.DeepEqual(got.ExcludedDirs, wantExcluded) {
			t.Fatalf("strict=%v: unexpected scan: %+v, %v", strict, got, err)
		}
	}
	for _, invalid := range []string{"", ".", "..", "a/b", "a\\b", "index.md", "log.md", "note.md", "a,b", "a\nb"} {
		if _, err := ScanAll(root, ScanOptions{ExcludeDirs: []string{invalid}}); err == nil {
			t.Errorf("accepted invalid exclusion %q", invalid)
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.Symlink("missing", filepath.Join(root, "generated")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("docs", filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	if _, err := ScanAll(root, ScanOptions{RequireRegular: true, ExcludeDirs: []string{"generated"}}); err == nil {
		t.Fatal("unexcluded directory symlink must still fail")
	}
	if err := os.Remove(filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	got, err := ScanAll(root, ScanOptions{RequireRegular: true, ExcludeDirs: []string{"generated"}})
	if err != nil || !reflect.DeepEqual(got.ExcludedDirs, []string{filepath.Join(root, "generated"), filepath.Join(root, "nested/generated"), filepath.Join(root, "node_modules")}) {
		t.Fatalf("excluded symlink must not be followed: %+v, %v", got, err)
	}
}
