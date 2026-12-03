package scanner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInspectResource(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"action.yml", "..example.md", "docs/index.md"} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte("content"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		path    string
		exists  bool
		isDir   bool
		wantErr bool
	}{
		{"action.yml", true, false, false},
		{"..example.md", true, false, false},
		{"docs/index.md", true, false, false},
		{"docs", true, true, false},
		{".", true, true, false},
		{"absent.txt", false, false, false},
		{"absent/directory/file.md", false, false, false},
		{"action.yml/child", false, false, false},
		{"../outside", false, false, true},
		{"docs/../action.yml", false, false, true},
		{root, false, false, true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			info, err := InspectResource(root, filepath.FromSlash(tc.path))
			if (err != nil) != tc.wantErr || (info != nil) != tc.exists || (info != nil && info.IsDir() != tc.isDir) {
				t.Fatalf("info=%v err=%v; want exists=%v directory=%v error=%v", info, err, tc.exists, tc.isDir, tc.wantErr)
			}
		})
	}
}

func TestInspectResourceRejectsSymlinkComponents(t *testing.T) {
	t.Parallel()
	root, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "target.txt"), []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "linked-dir")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "target.txt"), filepath.Join(root, "linked-file")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"linked-dir/target.txt", "linked-dir/absent.txt", "linked-file"} {
		info, err := InspectResource(root, filepath.FromSlash(path))
		if err == nil || info != nil {
			t.Fatalf("symlink resource %s was accepted: %v, %v", path, info, err)
		}
	}
}
