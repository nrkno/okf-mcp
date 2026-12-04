package checker

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/nrkno/plattform-okf-mcp/internal/graph"
	"github.com/nrkno/plattform-okf-mcp/internal/index"
	"github.com/nrkno/plattform-okf-mcp/internal/profile"
	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

// GraphSnapshot is a graph export captured from a stable inventory. Files lists
// all selected Markdown files; Unindexed lists non-reserved files that the
// canonical parser does not recognize as concepts. These inventories are sorted.
// Successful capture establishes neither document conformance nor graph validity.
type GraphSnapshot struct {
	Graph         *graph.Graph
	Scope         string
	ProfilePath   string
	ProfileLoaded bool
	InputSHA256   string
	Files         []string
	Unindexed     []string
	Reserved      []string
	ExcludedDirs  []string
	IgnoreFile    string
	IgnoredFiles  []string
	IgnoredDirs   []string
}

// CaptureGraph captures the selected graph without running validation. It uses
// the same scope, profile loading, file capture and consistency checks as Run,
// while retaining dangling references and allowing empty or non-concept Markdown.
// Malformed concept YAML, invalid selected profiles and I/O failures are errors;
// a missing optional profile yields an untyped graph. Mode is not used. FilePath
// and KnownTypes belong to document validation and are rejected here.
func CaptureGraph(ctx context.Context, opts Options) (*GraphSnapshot, error) {
	if opts.FilePath != "" || len(opts.KnownTypes) != 0 {
		return nil, fmt.Errorf("graph capture does not accept file_path or known_types")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return nil, err
	}
	profilePath := opts.Profile
	if profilePath == "" {
		profilePath = filepath.Join(root, ".okf-profile.yaml")
	} else if !filepath.IsAbs(profilePath) {
		profilePath = filepath.Join(root, profilePath)
	}
	profileInput, err := readInput(profilePath)
	if cancelErr := ctx.Err(); cancelErr != nil {
		return nil, cancelErr
	}
	profileMissing := os.IsNotExist(err) && opts.Profile == "" && !opts.RequireProfile
	if err != nil && !profileMissing {
		return nil, fmt.Errorf("read profile %s: %w", displayPath(root, profilePath), err)
	}
	var prof *profile.Profile
	if !profileMissing {
		prof, err = profile.ParseStrict(profileInput.data)
		if err != nil {
			return nil, fmt.Errorf("parse profile %s: %w", displayPath(root, profilePath), err)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	scope := opts.Path
	if scope == "" {
		scope = "."
	}
	if !filepath.IsAbs(scope) {
		scope = filepath.Join(root, scope)
	}
	scope = filepath.Clean(scope)
	if err := checkScope(root, scope, false); err != nil {
		return nil, err
	}
	ignore, err := scanner.LoadIgnore(root)
	if err != nil {
		return nil, err
	}
	scanOpts := scanner.ScanOptions{EnableHidden: opts.EnableHidden, RequireRegular: true, ExcludeDirs: opts.ExcludeDirs, Ignore: ignore}
	files, docPaths, excluded, err := inventory(root, scope, scanOpts)
	if err != nil {
		return nil, err
	}
	inputs := make(map[string]input, len(files))
	contents := make(map[string][]byte, len(files))
	for _, path := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		captured, err := readInput(filepath.Join(root, path))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		inputs[path], contents[path] = captured, captured.data
	}
	resources := resourceSnapshot{root: root, entries: make(map[string]fs.FileInfo)}
	idx := index.New(root, scanOpts, prof)
	if err := idx.RebuildFromSnapshotContext(ctx, contents, resources.lookup); err != nil {
		return nil, fmt.Errorf("build captured graph: %w", err)
	}

	snapshot := &GraphSnapshot{
		Graph: idx.Graph(), Scope: displayPath(root, scope),
		ProfilePath: displayPath(root, profilePath), ProfileLoaded: !profileMissing,
		Files: files, Unindexed: []string{}, Reserved: []string{}, ExcludedDirs: excluded.directories,
		IgnoreFile: ignore.File(), IgnoredFiles: excluded.ignoredFiles, IgnoredDirs: excluded.ignoredDirs,
	}
	for _, path := range files {
		if !docPaths[path] {
			snapshot.Reserved = append(snapshot.Reserved, path)
		} else if _, indexed := snapshot.Graph.Nodes[path]; !indexed {
			snapshot.Unindexed = append(snapshot.Unindexed, path)
		}
	}
	if err := unchanged(ctx, root, scope, scanOpts, files, excluded, inputs, profilePath, profileInput, profileMissing, false); err != nil {
		return nil, err
	}
	if err := resources.unchanged(ctx); err != nil {
		return nil, err
	}
	snapshot.InputSHA256 = digest(profileInput.data, files, contents, resources.entries, ignore.Digest())
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return snapshot, nil
}
