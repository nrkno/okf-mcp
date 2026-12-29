package scanner

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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

func TestReadFileContainment(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "root-sibling") // shares root's name as a prefix
	for _, dir := range []string{filepath.Join(root, "docs"), outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, body := range map[string]string{
		filepath.Join(root, "docs", "real.md"): "inside",
		filepath.Join(outside, "secret.md"):    "secret",
	} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{
		filepath.Join(root, "relative.md"):   filepath.Join("docs", "real.md"),
		filepath.Join(root, "absolute.md"):   filepath.Join(root, "docs", "real.md"),
		filepath.Join(root, "reentrant.md"):  filepath.Join("..", "root", "docs", "real.md"),
		filepath.Join(root, "linked-docs"):   "docs",
		filepath.Join(root, "escape.md"):     filepath.Join("..", "root-sibling", "secret.md"),
		filepath.Join(root, "escape-abs.md"): filepath.Join(outside, "secret.md"),
		filepath.Join(root, "chain.md"):      "escape.md",
		filepath.Join(root, "escape-dir"):    outside,
		filepath.Join(root, "broken.md"):     filepath.Join(outside, "absent.md"),
		filepath.Join(base, "root-alias"):    root,
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}

	for _, start := range []string{root, filepath.Join(base, "root-alias")} {
		for _, rel := range []string{"docs/real.md", "relative.md", "absolute.md", "reentrant.md", "linked-docs/real.md"} {
			if data, err := ReadFile(start, filepath.FromSlash(rel)); err != nil || string(data) != "inside" {
				t.Errorf("ReadFile(%s, %s) = %q, %v; want inside content", start, rel, data, err)
			}
		}
		for _, rel := range []string{"escape.md", "escape-abs.md", "chain.md", "escape-dir/secret.md", "broken.md", "../root-sibling/secret.md"} {
			data, err := ReadFile(start, filepath.FromSlash(rel))
			if data != nil || !errors.Is(err, ErrOutsideRoot) {
				t.Errorf("ReadFile(%s, %s) = %q, %v; want ErrOutsideRoot", start, rel, data, err)
			} else if strings.Contains(err.Error(), base) {
				t.Errorf("ReadFile(%s, %s) error names an absolute location: %v", start, rel, err)
			}
		}
		if _, err := ReadFile(start, "missing.md"); !errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrOutsideRoot) {
			t.Errorf("missing file: got %v, want ErrNotExist", err)
		}
	}
}

// TestReadFileContainmentUnderReplacement flips a file or a parent directory
// between inside and outside targets while ReadFile runs. The absolute inside
// links exercise the resolving path, and the regular file can become an outside
// link after its path was resolved.
func TestReadFileContainmentUnderReplacement(t *testing.T) {
	for _, tc := range []struct{ name, flip, rel, inside, outside string }{
		{"regular file", "doc.md", "doc.md", "", "../outside/doc.md"},
		{"relative file", "doc.md", "doc.md", "real/doc.md", "../outside/doc.md"},
		{"absolute file", "doc.md", "doc.md", "ROOT/real/doc.md", "../outside/doc.md"},
		{"parent", "docs", "docs/doc.md", "real", "../outside"},
		{"absolute parent", "docs", "docs/doc.md", "ROOT/real", "../outside"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			root := filepath.Join(base, "root")
			for path, body := range map[string]string{
				filepath.Join(root, "real", "doc.md"):    "inside",
				filepath.Join(base, "outside", "doc.md"): "secret",
			} {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			flip := func(target string) error {
				staged := filepath.Join(base, "staged")
				var err error
				if target == "" {
					err = os.WriteFile(staged, []byte("inside"), 0o644)
				} else {
					err = os.Symlink(strings.Replace(target, "ROOT", root, 1), staged)
				}
				if err != nil {
					return err
				}
				return os.Rename(staged, filepath.Join(root, tc.flip))
			}
			if err := errors.Join(flip(tc.outside), flip(tc.inside)); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			stop, done := make(chan struct{}), make(chan error, 1)
			go func() {
				for {
					select {
					case <-stop:
						done <- nil
						return
					default:
						if err := errors.Join(flip(tc.outside), flip(tc.inside)); err != nil {
							done <- err
							return
						}
					}
				}
			}()
			var served, refused int
			for range 5000 {
				data, err := ReadFile(root, filepath.FromSlash(tc.rel))
				switch {
				case err == nil && string(data) == "inside":
					served++
				case data == nil && errors.Is(err, ErrOutsideRoot):
					refused++
				default:
					t.Errorf("ReadFile = %q, %v; want inside content or ErrOutsideRoot", data, err)
				}
				if t.Failed() {
					break
				}
			}
			close(stop)
			if err := <-done; err != nil {
				t.Skipf("cannot replace links atomically here: %v", err)
			}
			t.Logf("served %d, refused %d", served, refused)
		})
	}
}
