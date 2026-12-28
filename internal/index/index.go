// Package index builds and exposes an in-memory index of OKF markdown docs.
package index

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/nrkno/plattform-okf-mcp/internal/graph"
	"github.com/nrkno/plattform-okf-mcp/internal/parser"
	"github.com/nrkno/plattform-okf-mcp/internal/profile"
	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

// ReservedFile holds metadata for a file the OKF standard reserves for its own
// use (e.g. index.md, log.md). These files are never returned by Docs().
type ReservedFile struct {
	FilePath       string // relative path (e.g. "index.md", "docs/log.md")
	HasFrontmatter bool
	Type           string // from frontmatter if present, empty otherwise
	Bundle         string // nearest ancestor dir containing index.md
}

// TreeNode represents a node in the bundle tree.
type TreeNode struct {
	Name     string     `json:"name"`               // filename or directory name
	Path     string     `json:"path"`               // relative path from scan root
	Type     string     `json:"type"`               // "file", "directory", "reserved"
	DocType  string     `json:"doc_type,omitempty"` // from frontmatter (e.g. "Architecture")
	Title    string     `json:"title,omitempty"`    // from frontmatter
	Bundle   string     `json:"bundle,omitempty"`   // only on file/reserved leaves
	Children []TreeNode `json:"children,omitempty"` // non-nil for directories
}

// Index holds the set of parsed OKF docs for a directory tree.
// It is safe for concurrent use: mcp-go dispatches handlers in goroutines.
type Index struct {
	dir      string // absolute path to scan root
	scanOpts scanner.ScanOptions
	profile  *profile.Profile
	mu       sync.Mutex
	docs     []parser.Doc
	reserved []ReservedFile
	graph    *graph.Graph
}

// New returns an empty Index rooted at dir.
// Call Rebuild to populate it.
func New(dir string, opts scanner.ScanOptions, prof *profile.Profile) *Index {
	if prof == nil {
		prof = profile.Default()
	}
	opts.ExcludeDirs = slices.Clone(opts.ExcludeDirs)
	return &Index{dir: dir, scanOpts: opts, profile: prof}
}

// Dir returns the absolute path to the scan root for this Index.
// Used by handlers to resolve relative doc paths for os.ReadFile.
func (idx *Index) Dir() string {
	return idx.dir
}

// ScanOptions returns the immutable scan configuration selected at startup.
func (idx *Index) ScanOptions() scanner.ScanOptions {
	opts := idx.scanOpts
	opts.ExcludeDirs = slices.Clone(opts.ExcludeDirs)
	return opts
}

// Rebuild scans idx.dir, parses every .md file, and replaces the internal doc
// and reserved slices atomically.
//
// Per-file parse errors are logged to stderr and skipped — they do not cause
// Rebuild to return an error.
// If no conformant docs are found the result is logged as a warning to stderr
// and Rebuild returns nil (invariant I-7: zero docs is not an error).
func (idx *Index) Rebuild() error {
	_, err := idx.rebuild(false)
	return err
}

// RebuildForLinks refuses to silently drop links when a source fails parsing.
// Return this rebuild's graph directly: another concurrent discovery call could
// otherwise replace it with a more permissive projection before the query.
func (idx *Index) RebuildForLinks() (*graph.Graph, error) {
	return idx.rebuild(true)
}

func (idx *Index) rebuild(requireParsed bool) (*graph.Graph, error) {
	opts := idx.scanOpts
	ignore, err := scanner.LoadIgnore(idx.dir)
	if err != nil {
		return nil, fmt.Errorf("index: %w", err)
	}
	opts.Ignore = ignore
	result, err := scanner.ScanAll(idx.dir, opts)
	if err != nil {
		return nil, fmt.Errorf("index: scan %s: %w", idx.dir, err)
	}

	for _, path := range result.ExcludedDirs {
		rel, err := filepath.Rel(idx.dir, path)
		if err != nil {
			return nil, fmt.Errorf("index: excluded directory %q: %w", path, err)
		}
		fmt.Fprintf(os.Stderr, "okf-mcp: excluded directory %q\n", filepath.ToSlash(rel))
	}

	for _, paths := range [][]string{result.IgnoredFiles, result.IgnoredDirs} {
		for _, path := range paths {
			rel, err := filepath.Rel(idx.dir, path)
			if err != nil {
				return nil, fmt.Errorf("index: ignored path %q: %w", path, err)
			}
			fmt.Fprintf(os.Stderr, "okf-mcp: ignored by %s: %q\n", scanner.IgnoreFilename, filepath.ToSlash(rel))
		}
	}
	var docs []parser.Doc
	for _, absPath := range result.Docs {
		doc, ok, parseErr := parser.Parse(absPath)
		if parseErr != nil {
			if requireParsed {
				rel, err := filepath.Rel(idx.dir, absPath)
				if err != nil {
					return nil, fmt.Errorf("index: cannot determine source path: %w", err)
				}
				return nil, fmt.Errorf("incomplete link graph: could not read or parse %q. Run validate_doc with type graph for details", filepath.ToSlash(rel))
			}
			fmt.Fprintf(os.Stderr, "okf-mcp: WARN: skipping %s: %v\n", absPath, parseErr)
			continue
		}
		if !ok {
			// File had no valid frontmatter or missing type — skip silently;
			// parser already handles I-3 semantics.
			continue
		}

		// Invariant I-1: store paths relative to the scan root so tool handlers
		// always emit paths relative to cwd.
		rel, relErr := filepath.Rel(idx.dir, absPath)
		if relErr != nil {
			fmt.Fprintf(os.Stderr, "okf-mcp: WARN: could not relativize %s: %v\n", absPath, relErr)
			continue
		}
		doc.FilePath = rel
		docs = append(docs, doc)
	}

	var reserved []ReservedFile
	for _, absPath := range result.Reserved {
		rel, relErr := filepath.Rel(idx.dir, absPath)
		if relErr != nil {
			fmt.Fprintf(os.Stderr, "okf-mcp: WARN: could not relativize %s: %v\n", absPath, relErr)
			continue
		}
		rf := ReservedFile{FilePath: rel}
		rf.HasFrontmatter, rf.Type = detectReservedFrontmatter(absPath)
		reserved = append(reserved, rf)
	}

	setBundles(docs, reserved)

	if len(docs) == 0 {
		fmt.Fprintf(os.Stderr, "okf-mcp: WARN: no conformant OKF docs found in %s\n", idx.dir)
	}

	// Publish the derived graph and its source slices together so readers
	// never observe an index with a graph from another rebuild (I-20, I-28).
	g := graph.Build(docs, idx.dir, idx.profile)
	if err := ignore.Unchanged(); err != nil {
		return nil, fmt.Errorf("index: %w", err)
	}
	idx.replace(docs, reserved, g)
	return g, nil
}

// RebuildFromSnapshot replaces the index from a complete captured Markdown
// inventory. Keys are clean paths relative to the scan root, including reserved
// files. Selection and hidden-directory rules belong to the inventory producer;
// this method processes every supplied entry without further filtering.
// Unlike Rebuild, concept parsing failures abort without publishing a partial index.
// Files without a non-empty type remain unindexed (I-3).
// The caller must not mutate contents while this method runs.
func (idx *Index) RebuildFromSnapshot(contents map[string][]byte) error {
	return idx.RebuildFromSnapshotContext(context.Background(), contents, nil)
}

// RebuildFromSnapshotContext adds cooperative cancellation and an optional
// resource lookup to RebuildFromSnapshot. It never publishes a partial graph.
func (idx *Index) RebuildFromSnapshotContext(ctx context.Context, contents map[string][]byte, resources graph.ResourceLookup) error {
	paths := make([]string, 0, len(contents))
	for path := range contents {
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == "." || filepath.IsAbs(path) || filepath.Clean(path) != path ||
			path == ".." || strings.HasPrefix(path, ".."+string(filepath.Separator)) || filepath.Ext(path) != ".md" {
			return fmt.Errorf("index: invalid snapshot path %q", path)
		}
		paths = append(paths, path)
	}
	sort.Strings(paths)

	var docs []parser.Doc
	var reserved []ReservedFile
	for _, path := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		data := contents[path]
		switch filepath.Base(path) {
		case "index.md", "log.md":
			// Reserved metadata does not determine graph membership. Its
			// conformance belongs to document validation, not graph-only checks.
			hasFrontmatter, typ, _ := detectReservedContent(data)
			reserved = append(reserved, ReservedFile{FilePath: path, HasFrontmatter: hasFrontmatter, Type: typ})
		default:
			doc, ok, err := parser.ParseContent(path, data)
			if err != nil {
				return fmt.Errorf("index: parse %s: %w", path, err)
			}
			if ok {
				docs = append(docs, doc)
			}
		}
	}
	setBundles(docs, reserved)
	g, err := graph.BuildSnapshotContext(ctx, docs, idx.dir, idx.profile, contents, resources)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	idx.replace(docs, reserved, g)
	return nil
}

func (idx *Index) replace(docs []parser.Doc, reserved []ReservedFile, g *graph.Graph) {
	idx.mu.Lock()
	idx.docs = docs
	idx.reserved = reserved
	idx.graph = g
	idx.mu.Unlock()
}

func setBundles(docs []parser.Doc, reserved []ReservedFile) {
	reservedSet := make(map[string]bool, len(reserved))
	for _, rf := range reserved {
		reservedSet[rf.FilePath] = true
	}
	for i := range docs {
		docs[i].Bundle = resolveBundle(docs[i].FilePath, reservedSet)
	}
	for i := range reserved {
		reserved[i].Bundle = resolveBundle(reserved[i].FilePath, reservedSet)
	}
}

// Graph returns the graph projection from the last Rebuild.
// The returned graph is never nil: an empty corpus yields an empty but
// initialized graph (I-28).
func (idx *Index) Graph() *graph.Graph {
	idx.mu.Lock()
	defer idx.mu.Unlock()

	if idx.graph == nil {
		return graph.Build(nil, idx.dir, idx.profile)
	}
	return idx.graph
}

// Docs returns a copy of the indexed doc slice.
// The caller is free to mutate the returned slice without affecting the index.
func (idx *Index) Docs() []parser.Doc {
	idx.mu.Lock()
	defer idx.mu.Unlock()

	if len(idx.docs) == 0 {
		return nil
	}
	out := make([]parser.Doc, len(idx.docs))
	copy(out, idx.docs)
	return out
}

// Tags returns a sorted, deduplicated list of all tags across all indexed docs.
func (idx *Index) Tags() []string {
	idx.mu.Lock()
	defer idx.mu.Unlock()

	seen := make(map[string]struct{})
	for _, doc := range idx.docs {
		for _, tag := range doc.Tags {
			seen[tag] = struct{}{}
		}
	}

	tags := make([]string, 0, len(seen))
	for tag := range seen {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	return tags
}

// Reserved returns a copy of the reserved file metadata from the last Rebuild.
// Reserved files (index.md, log.md) never appear in Docs() (invariant I-4).
func (idx *Index) Reserved() []ReservedFile {
	idx.mu.Lock()
	defer idx.mu.Unlock()

	if len(idx.reserved) == 0 {
		return nil
	}
	out := make([]ReservedFile, len(idx.reserved))
	copy(out, idx.reserved)
	return out
}

// Tree returns the bundle tree for the current index state.
// Root node represents the scan root. Children are directories and files.
// Reserved files appear with type "reserved". Content files with type "file".
// Empty index returns a root node with no children.
func (idx *Index) Tree() TreeNode {
	idx.mu.Lock()
	docs := idx.docs
	reserved := idx.reserved
	idx.mu.Unlock()

	root := TreeNode{
		Name:     ".",
		Path:     "",
		Type:     "directory",
		Children: []TreeNode{},
	}

	// Insert all docs as file nodes.
	for _, doc := range docs {
		insertNode(&root, doc.FilePath, TreeNode{
			Name:    filepath.Base(doc.FilePath),
			Path:    doc.FilePath,
			Type:    "file",
			DocType: doc.Type,
			Title:   doc.Title,
			Bundle:  doc.Bundle,
		})
	}

	// Insert reserved files.
	for _, rf := range reserved {
		insertNode(&root, rf.FilePath, TreeNode{
			Name:    filepath.Base(rf.FilePath),
			Path:    rf.FilePath,
			Type:    "reserved",
			DocType: rf.Type,
			Bundle:  rf.Bundle,
		})
	}

	// Ensure root has no children if both slices are empty.
	if len(docs) == 0 && len(reserved) == 0 {
		root.Children = nil
	}

	return root
}

// resolveBundle computes the bundle identifier for a file by walking up from
// its parent directory to find the nearest ancestor containing an index.md.
// reservedSet is the set of reserved file paths (including all index.md files).
// Returns the directory containing index.md, or the immediate parent directory
// as fallback.
func resolveBundle(filePath string, reservedSet map[string]bool) string {
	dir := filepath.Dir(filePath)

	for d := dir; ; d = filepath.Dir(d) {
		candidate := filepath.Join(d, "index.md")
		if reservedSet[candidate] {
			return d
		}
		if d == "." || d == "" {
			break
		}
		parent := filepath.Dir(d)
		if parent == d { // reached root
			break
		}
	}

	// Fallback: immediate parent directory.
	return dir
}

// insertNode places a leaf node into the tree at the path given by segments.
// Intermediate directory nodes are created as needed.
func insertNode(root *TreeNode, filePath string, node TreeNode) {
	segments := strings.Split(filePath, string(filepath.Separator))
	current := root
	for _, seg := range segments[:len(segments)-1] {
		child := findChild(current, seg)
		if child == nil {
			child = &TreeNode{
				Name:     seg,
				Path:     seg,
				Type:     "directory",
				Children: []TreeNode{},
			}
			// Build the cumulative path.
			if current.Path == "" {
				child.Path = seg
			} else {
				child.Path = current.Path + string(filepath.Separator) + seg
			}
			current.Children = append(current.Children, *child)
			child = &current.Children[len(current.Children)-1]
		}
		current = child
	}
	current.Children = append(current.Children, node)
}

// findChild returns a pointer to the child of dir with the given name, or nil.
func findChild(dir *TreeNode, name string) *TreeNode {
	for i := range dir.Children {
		if dir.Children[i].Name == name {
			return &dir.Children[i]
		}
	}
	return nil
}

// reservedFrontmatter is used to extract just the type field from reserved
// file frontmatter without needing the full parser.Doc schema.
type reservedFrontmatter struct {
	Type string `yaml:"type"`
}

// detectReservedFrontmatter reads a reserved file and returns whether it has
// frontmatter and, if so, the value of its "type" field.
func detectReservedFrontmatter(absPath string) (hasFrontmatter bool, typ string) {
	data, err := os.ReadFile(absPath)
	if err != nil {
		return false, ""
	}
	hasFrontmatter, typ, _ = detectReservedContent(data)
	return hasFrontmatter, typ
}

func detectReservedContent(data []byte) (hasFrontmatter bool, typ string, err error) {
	fmInfo := parser.DetectFrontmatter(string(data))
	if !fmInfo.HasFrontmatter {
		return false, "", nil
	}
	var fm reservedFrontmatter
	if err := parser.DecodeFrontmatter(fmInfo.YAMLBlock, &fm); err != nil {
		return true, "", err
	}
	return true, fm.Type, nil
}
