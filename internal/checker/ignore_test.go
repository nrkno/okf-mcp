package checker

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

// Mutate only inputs at the capture/recheck boundary, without sleep or mocks.
func TestIgnoreConsistency(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		want string
	}{
		{"unchanged", ""},
		{"ignored content changed", ""},
		{"ignored file appeared", "ignored path inventory changed"},
		{"policy changed", ".okfignore changed"},
		{"policy disappeared", ".okfignore changed"},
		{"policy appeared", ".okfignore changed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			docPath := filepath.Join(root, "doc.md")
			profilePath := filepath.Join(root, ".okf-profile.yaml")
			policyPath := filepath.Join(root, scanner.IgnoreFilename)
			writeInput(t, docPath, "original\n")
			if tc.name != "policy appeared" {
				writeInput(t, policyPath, "*.draft.md\n")
			}
			draft := filepath.Join(root, "a.draft.md")
			if tc.name != "policy appeared" {
				writeInput(t, draft, "scratch\n")
			}
			ignore, err := scanner.LoadIgnore(root)
			if err != nil {
				t.Fatal(err)
			}
			opts := scanner.ScanOptions{RequireRegular: true, Ignore: ignore}
			files, _, exclusions, err := inventory(root, root, opts)
			if err != nil {
				t.Fatal(err)
			}
			if len(files) != 1 || files[0] != "doc.md" {
				t.Fatalf("unexpected selected inventory: %v", files)
			}
			doc, err := readInput(docPath)
			if err != nil {
				t.Fatal(err)
			}
			switch tc.name {
			case "ignored content changed":
				writeInput(t, draft, "edited scratch\n")
			case "ignored file appeared":
				writeInput(t, filepath.Join(root, "b.draft.md"), "scratch\n")
			case "policy changed":
				writeInput(t, policyPath, "*.draft.md\n# comment\n")
			case "policy disappeared":
				if err := os.Remove(policyPath); err != nil {
					t.Fatal(err)
				}
			case "policy appeared":
				writeInput(t, policyPath, "# new policy\n")
			}
			err = unchanged(context.Background(), root, root, opts, files, exclusions,
				map[string]input{"doc.md": doc}, profilePath, input{}, true, false)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("unchanged selected inputs failed: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("wanted %q, got %v", tc.want, err)
			}
		})
	}
}
