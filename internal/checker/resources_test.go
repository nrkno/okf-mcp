package checker

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestResourceConsistency(t *testing.T) {
	t.Parallel()
	for _, mutation := range []string{"unchanged file", "unchanged missing", "appeared", "removed", "replaced", "modified", "became directory", "became symlink"} {
		t.Run(mutation, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			path := filepath.Join(root, "resource.txt")
			if mutation != "unchanged missing" && mutation != "appeared" {
				writeInput(t, path, "original resource\n")
			}
			resources := resourceSnapshot{root: root, entries: make(map[string]fs.FileInfo)}
			if _, err := resources.lookup("resource.txt"); err != nil {
				t.Fatal(err)
			}
			before := digest(nil, nil, nil, resources.entries, "")
			switch mutation {
			case "appeared", "modified":
				writeInput(t, path, "different resource\n")
			case "removed":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "replaced", "became directory", "became symlink":
				if err := os.Rename(path, filepath.Join(root, "previous.txt")); err != nil {
					t.Fatal(err)
				}
				switch mutation {
				case "replaced":
					writeInput(t, path, "original resource\n")
					info := resources.entries["resource.txt"]
					if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
						t.Fatal(err)
					}
				case "became directory":
					if err := os.Mkdir(path, 0o700); err != nil {
						t.Fatal(err)
					}
				case "became symlink":
					if err := os.Symlink("previous.txt", path); err != nil {
						t.Skipf("symlinks unavailable: %v", err)
					}
				}
			}
			err := resources.unchanged(context.Background())
			unchanged := mutation == "unchanged file" || mutation == "unchanged missing"
			if (err == nil) != unchanged {
				t.Fatalf("mutation %q: unchanged check = %v", mutation, err)
			}
			if before != digest(nil, nil, nil, resources.entries, "") {
				t.Fatal("rechecking replaced captured resource observations")
			}
		})
	}
}

func TestResourceFingerprintTracksExistenceAndKind(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	resources := resourceSnapshot{root: root, entries: make(map[string]fs.FileInfo)}
	if _, err := resources.lookup("resource"); err != nil {
		t.Fatal(err)
	}
	missing := digest(nil, nil, nil, resources.entries, "")
	writeInput(t, filepath.Join(root, "resource"), "data")
	delete(resources.entries, "resource")
	if _, err := resources.lookup("resource"); err != nil {
		t.Fatal(err)
	}
	present := digest(nil, nil, nil, resources.entries, "")
	if missing == present {
		t.Fatal("resource appearance did not affect input fingerprint")
	}
	if err := os.Remove(filepath.Join(root, "resource")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "resource"), 0o700); err != nil {
		t.Fatal(err)
	}
	delete(resources.entries, "resource")
	if _, err := resources.lookup("resource"); err != nil {
		t.Fatal(err)
	}
	if directory := digest(nil, nil, nil, resources.entries, ""); directory == present || directory == missing {
		t.Fatal("resource kind did not affect input fingerprint")
	}
}
