package checker

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

const adaptiveProfile = "name: example\nversion: '1.0'\nconcept_types:\n  - name: note\n"

func adaptiveDoc(typ, body string) string {
	return "---\ntype: " + typ + "\ntitle: A note\ndescription: A useful note\ntags: [one, two]\n---\n# A note\n" + body
}

func assertSkipped(t *testing.T, report Report, check string) {
	t.Helper()
	for _, skip := range report.ChecksSkipped {
		if skip.Check == check && skip.Reason == "profile_missing" {
			if slices.Contains(report.ChecksCompleted, check) {
				t.Errorf("check %q is both completed and skipped", check)
			}
			return
		}
	}
	t.Errorf("missing profile-dependent skip %q: %+v", check, report.ChecksSkipped)
}

func TestApplicableChecksWithoutProfile(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		mode     Mode
		dangling bool
		exit     int
	}{
		{"all valid", All, false, 0},
		{"graph valid", Graph, false, 0},
		{"documents valid", Documents, false, 0},
		{"all dangling", All, true, 1},
		{"graph dangling", Graph, true, 1},
		{"documents excludes graph", Documents, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			body := ""
			if tc.dangling {
				body = "\n[Missing](/missing.md)\n"
			}
			writeInput(t, filepath.Join(root, "note.md"), adaptiveDoc("future-type", body))
			writeInput(t, filepath.Join(root, "index.md"), "# Notes\n")
			writeInput(t, filepath.Join(root, "log.md"), "---\ntype: Log\n---\n## 2026-12-03\n[Note](/note.md)\n")
			r := Run(context.Background(), Options{Mode: tc.mode, Root: root})
			if r.ExitCode() != tc.exit || !r.Complete || r.ProfileLoaded || r.ProfileRequired || r.TypeVocabularyChecked {
				t.Fatalf("profile-independent result: %+v", r)
			}
			if r.Summary.Files != 3 || r.Summary.Documents != 1 || r.Summary.Reserved != 2 {
				t.Errorf("inventory counts: %+v", r.Summary)
			}
			assertSkipped(t, r, "profile")
			assertSkipped(t, r, "type_vocabulary")
			if tc.mode == Documents {
				if slices.Contains(r.ChecksCompleted, "dangling") || len(r.ChecksSkipped) != 2 {
					t.Errorf("documents-only selected graph checks: %+v", r)
				}
			} else {
				for _, check := range []string{"inventory", "dangling", "orphans"} {
					if !slices.Contains(r.ChecksCompleted, check) {
						t.Errorf("applicable graph check %q was omitted: %+v", check, r)
					}
				}
				for _, check := range []string{"profile_violations", "invariants", "superseded_deps"} {
					assertSkipped(t, r, check)
				}
			}
		})
	}
}

func TestProfileFallbackDoesNotHideFailures(t *testing.T) {
	t.Parallel()
	for _, mode := range []Mode{All, Graph, Documents, Profile} {
		for _, kind := range []string{"required missing", "explicit missing", "malformed", "nonregular"} {
			t.Run(string(mode)+"/"+kind, func(t *testing.T) {
				t.Parallel()
				root := t.TempDir()
				writeInput(t, filepath.Join(root, "note.md"), adaptiveDoc("note", ""))
				opts := Options{Mode: mode, Root: root}
				wantExit := 2
				switch kind {
				case "required missing":
					opts.RequireProfile = true
				case "explicit missing":
					opts.Profile = "missing.yaml"
				case "malformed":
					writeInput(t, filepath.Join(root, ".okf-profile.yaml"), "concept_types: [\n")
					wantExit = 1
				case "nonregular":
					if err := os.Mkdir(filepath.Join(root, ".okf-profile.yaml"), 0o700); err != nil {
						t.Fatal(err)
					}
				}
				r := Run(context.Background(), opts)
				if r.ExitCode() != wantExit || r.Complete || r.ProfileLoaded || len(r.ChecksSkipped) != 0 {
					t.Fatalf("profile failure was downgraded: %+v", r)
				}
				if kind == "required missing" || kind == "explicit missing" || mode == Profile {
					if !r.ProfileRequired {
						t.Error("effective profile requirement was not reported")
					}
				}
			})
		}
	}
	t.Run("profile-only always requires a profile", func(t *testing.T) {
		r := Run(context.Background(), Options{Mode: Profile, Root: t.TempDir()})
		if r.ExitCode() != 2 || !r.ProfileRequired {
			t.Fatalf("profile-only missing result: %+v", r)
		}
	})
}

func TestCallerVocabularyCannotWidenProfile(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		profile    bool
		typ        string
		knownTypes []string
		exit       int
	}{
		{"open without vocabulary", false, "future", nil, 0},
		{"caller declares future type", false, "future", []string{"future"}, 0},
		{"caller rejects type", false, "future", []string{"note"}, 1},
		{"profile permits type", true, "note", nil, 0},
		{"caller agrees with profile", true, "note", []string{"note"}, 0},
		{"caller cannot widen profile", true, "future", []string{"future"}, 1},
		{"caller can narrow profile", true, "note", []string{"other"}, 1},
		{"both reject without duplicate finding", true, "future", []string{"other"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeInput(t, filepath.Join(root, "note.md"), adaptiveDoc(tc.typ, ""))
			if tc.profile {
				writeInput(t, filepath.Join(root, ".okf-profile.yaml"), adaptiveProfile)
			}
			r := Run(context.Background(), Options{Mode: Documents, Root: root, KnownTypes: tc.knownTypes})
			if r.ExitCode() != tc.exit || !r.Complete || r.ProfileLoaded != tc.profile || r.TypeVocabularyChecked != (tc.profile || len(tc.knownTypes) > 0) {
				t.Fatalf("vocabulary result: %+v", r)
			}
			unknownTypes := 0
			for _, f := range r.Findings {
				if f.Code == "W3" {
					unknownTypes++
				}
			}
			if unknownTypes != tc.exit {
				t.Errorf("W3 count = %d, want %d", unknownTypes, tc.exit)
			}
			if r.TypeVocabularyChecked && !slices.Contains(r.ChecksCompleted, "type_vocabulary") {
				t.Error("applied vocabulary not recorded in completed checks")
			}
		})
	}
}

func TestSingleFileDocumentsAndReservedOnlyCorpus(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		path    string
		content string
		exit    int
	}{
		{"document", "note.md", adaptiveDoc("note", ""), 0},
		{"index", "index.md", "# Notes\n", 0},
		{"log", "log.md", "---\ntype: Log\n---\n# Changes\n", 0},
		{"missing type", "note.md", "---\ntitle: Broken\n---\n", 1},
		{"invalid index", "index.md", "---\ntype: note\n---\n", 1},
		{"invalid log", "log.md", "# Changes\n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeInput(t, filepath.Join(root, tc.path), tc.content)
			writeInput(t, filepath.Join(root, "unselected.md"), "invalid document that must remain outside the requested file scope\n")
			r := Run(context.Background(), Options{Mode: Documents, Root: root, FilePath: tc.path})
			if r.ExitCode() != tc.exit || !r.Complete || r.Summary.Files != 1 || r.Scope != tc.path || !slices.Equal(r.Files, []string{tc.path}) {
				t.Fatalf("single file result: %+v", r)
			}
		})
	}
	for _, mode := range []Mode{All, Documents, Graph} {
		t.Run(string(mode)+" reserved-only corpus", func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeInput(t, filepath.Join(root, "index.md"), "# Notes\n")
			r := Run(context.Background(), Options{Mode: mode, Root: root})
			if r.ExitCode() != 0 || !r.Complete || r.Summary.Documents != 0 || r.Summary.Reserved != 1 {
				t.Fatalf("reserved-only result: %+v", r)
			}
		})
		t.Run(string(mode)+" reserved-only corpus with profile", func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			writeInput(t, filepath.Join(root, "index.md"), "# Notes\n")
			writeInput(t, filepath.Join(root, ".okf-profile.yaml"), adaptiveProfile)
			r := Run(context.Background(), Options{Mode: mode, Root: root})
			wantExit := 1
			if mode == Documents {
				wantExit = 0
			}
			if r.ExitCode() != wantExit || !r.Complete || !r.ProfileLoaded || r.Summary.Documents != 0 || r.Summary.Reserved != 1 {
				t.Fatalf("profile-backed reserved-only result: %+v", r)
			}
			if wantExit == 1 && (len(r.Findings) != 1 || r.Findings[0].Code != "EMPTY_CORPUS") {
				t.Fatalf("missing profile-backed empty-concept finding: %+v", r.Findings)
			}
		})
		t.Run(string(mode)+" empty corpus", func(t *testing.T) {
			t.Parallel()
			r := Run(context.Background(), Options{Mode: mode, Root: t.TempDir()})
			if r.ExitCode() != 1 || len(r.Findings) != 1 || r.Findings[0].Code != "EMPTY_CORPUS" {
				t.Fatalf("empty result: %+v", r)
			}
		})
	}
}

func TestSingleFileSelectionBoundaries(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"outside root", "missing file", "symlink parent", "symlink file", "directory", "wrong extension", "VCS file", "VCS subtree", "wrong mode", "subtree and file", "known types wrong mode"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base := t.TempDir()
			root := filepath.Join(base, "root")
			if err := os.Mkdir(root, 0o700); err != nil {
				t.Fatal(err)
			}
			writeInput(t, filepath.Join(root, "note.md"), adaptiveDoc("note", ""))
			writeInput(t, filepath.Join(base, "outside.md"), adaptiveDoc("note", ""))
			opts := Options{Mode: Documents, Root: root, FilePath: "note.md"}
			switch name {
			case "outside root":
				opts.FilePath = "../outside.md"
			case "missing file":
				opts.FilePath = "missing.md"
			case "symlink parent":
				if err := os.Symlink(base, filepath.Join(root, "link")); err != nil {
					t.Fatal(err)
				}
				opts.FilePath = "link/outside.md"
			case "symlink file":
				if err := os.Symlink(filepath.Join(base, "outside.md"), filepath.Join(root, "link.md")); err != nil {
					t.Fatal(err)
				}
				opts.FilePath = "link.md"
			case "directory":
				if err := os.Mkdir(filepath.Join(root, "folder.md"), 0o700); err != nil {
					t.Fatal(err)
				}
				opts.FilePath = "folder.md"
			case "wrong extension":
				writeInput(t, filepath.Join(root, "note.txt"), adaptiveDoc("note", ""))
				opts.FilePath = "note.txt"
			case "VCS file", "VCS subtree":
				if err := os.MkdirAll(filepath.Join(root, ".git", "nested"), 0o700); err != nil {
					t.Fatal(err)
				}
				writeInput(t, filepath.Join(root, ".git", "nested", "note.md"), adaptiveDoc("note", ""))
				opts.FilePath, opts.EnableHidden = ".git/nested/note.md", true
				if name == "VCS subtree" {
					opts.FilePath, opts.Path = "", ".git/nested"
				}
			case "wrong mode":
				opts.Mode = Graph
			case "subtree and file":
				opts.Path = "docs"
			case "known types wrong mode":
				opts.FilePath, opts.Mode, opts.KnownTypes = "", All, []string{"note"}
			}
			r := Run(context.Background(), opts)
			if r.ExitCode() != 2 || r.Complete || r.Status != "incomplete" {
				t.Fatalf("invalid selection was accepted: %+v", r)
			}
		})
	}
}

func TestSingleFileConsistencyDetectsNewProfile(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	path := filepath.Join(root, "note.md")
	profilePath := filepath.Join(root, ".okf-profile.yaml")
	writeInput(t, path, adaptiveDoc("note", ""))
	original, err := readInput(path)
	if err != nil {
		t.Fatal(err)
	}
	inputs := map[string]input{"note.md": original}
	err = unchanged(context.Background(), root, path, scanner.ScanOptions{RequireRegular: true}, []string{"note.md"}, scopeExclusions{}, inputs, profilePath, input{}, true, true)
	if err != nil {
		t.Fatalf("unchanged single file: %v", err)
	}
	writeInput(t, profilePath, adaptiveProfile)
	err = unchanged(context.Background(), root, path, scanner.ScanOptions{RequireRegular: true}, []string{"note.md"}, scopeExclusions{}, inputs, profilePath, input{}, true, true)
	if err == nil || !strings.Contains(err.Error(), "profile changed") {
		t.Fatalf("new profile was not detected: %v", err)
	}
}
