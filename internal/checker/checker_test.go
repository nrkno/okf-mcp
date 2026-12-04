package checker

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/index"
	"github.com/nrkno/plattform-okf-mcp/internal/profile"
	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

func writeInput(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Exercise the consistency boundary with real files, including modifications
// that retain size and timestamps and therefore need byte comparison.
func TestInputConsistency(t *testing.T) {
	t.Parallel()
	for _, mutation := range []string{"unchanged", "same size and timestamp", "new file", "removed file", "profile changed", "profile appeared"} {
		t.Run(mutation, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			docPath := filepath.Join(root, "doc.md")
			profilePath := filepath.Join(root, ".okf-profile.yaml")
			writeInput(t, docPath, "original\n")
			writeInput(t, profilePath, "original profile\n")
			doc, err := readInput(docPath)
			if err != nil {
				t.Fatal(err)
			}
			prof, err := readInput(profilePath)
			if err != nil {
				t.Fatal(err)
			}
			missing := false
			switch mutation {
			case "same size and timestamp":
				writeInput(t, docPath, "modified\n")
				if err := os.Chtimes(docPath, doc.info.ModTime(), doc.info.ModTime()); err != nil {
					t.Fatal(err)
				}
			case "new file":
				writeInput(t, filepath.Join(root, "new.md"), "new\n")
			case "removed file":
				if err := os.Remove(docPath); err != nil {
					t.Fatal(err)
				}
			case "profile changed":
				writeInput(t, profilePath, "changed profile\n")
			case "profile appeared":
				prof, missing = input{}, true
			}
			err = unchanged(context.Background(), root, root, scanner.ScanOptions{RequireRegular: true}, []string{"doc.md"}, nil, map[string]input{"doc.md": doc}, profilePath, prof, missing, false)
			if mutation == "unchanged" && err != nil {
				t.Fatalf("unchanged inputs: %v", err)
			}
			if mutation != "unchanged" && err == nil {
				t.Fatal("changed inputs were accepted")
			}
		})
	}
}

func TestInventoryDetectsParserOmissions(t *testing.T) {
	t.Parallel()
	idx := index.New(t.TempDir(), scanner.ScanOptions{}, profile.Default())
	contents := map[string][]byte{"missing-type.md": []byte("---\ntitle: Omitted\n---\n")}
	if err := idx.RebuildFromSnapshot(contents); err != nil {
		t.Fatal(err)
	}
	if len(idx.Docs()) != 0 {
		t.Fatal("fixture no longer exercises the missing-type indexing gate")
	}
	err := checkInventory([]string{"missing-type.md"}, map[string]bool{"missing-type.md": true}, idx)
	if err == nil || !strings.Contains(err.Error(), "mismatch") {
		t.Fatalf("omitted file must prevent successful graph checking: %v", err)
	}
}

func TestCanceledValidationCannotPass(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := Run(ctx, Options{Root: t.TempDir(), Path: ".", Mode: All})
	if r.ExitCode() != 2 || r.Complete || r.Status != "incomplete" {
		t.Fatalf("canceled result: %+v", r)
	}
}
