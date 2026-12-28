// Package checker runs blocking, profile-driven validation over a captured
// corpus. It reuses the document validator, index and graph without an MCP
// subprocess or an independently maintained rule vocabulary.
package checker

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/nrkno/plattform-okf-mcp/internal/graph"
	"github.com/nrkno/plattform-okf-mcp/internal/index"
	"github.com/nrkno/plattform-okf-mcp/internal/profile"
	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
	"github.com/nrkno/plattform-okf-mcp/internal/validator"
)

// Mode selects a complete validation operation or one concern.
type Mode string

const (
	All       Mode = "all"
	Documents Mode = "documents"
	Profile   Mode = "profile"
	Graph     Mode = "graph"
)

// Options defines the corpus boundary. Path and FilePath must be inside Root;
// links remain relative to Root even when Path selects a smaller subtree.
type Options struct {
	Mode           Mode
	Root           string
	Path           string
	FilePath       string // single-file documents mode; mutually exclusive with a subtree Path
	Profile        string
	RequireProfile bool
	KnownTypes     []string // optional additional vocabulary restriction in documents mode
	EnableHidden   bool
	ExcludeDirs    []string
}

// Finding is an actionable diagnostic. Blocking is independent of the label:
// all required graph findings block, including notification-level invariants.
type Finding struct {
	graph.LinkOrigin
	Code     string `json:"code"`
	Severity string `json:"severity"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	BodyLine int    `json:"body_line,omitempty"` // 1-based line in the Markdown body
	Target   string `json:"target,omitempty"`
	Heading  string `json:"heading,omitempty"`
	Message  string `json:"message"`
	Blocking bool   `json:"blocking"`
}

// Summary counts the independently inventoried files and reported findings.
type Summary struct {
	Files         int `json:"files"`
	Documents     int `json:"documents"`
	Reserved      int `json:"reserved"`
	Errors        int `json:"errors"`
	Warnings      int `json:"warnings"`
	Notifications int `json:"notifications"`
	Blocking      int `json:"blocking"`
}

// InvariantMatch makes vacuous rules visible without prohibiting future types.
type InvariantMatch struct {
	ID         string `json:"id"`
	SourceType string `json:"source_type"`
	Matched    int    `json:"matched"`
}

// SkippedCheck identifies an unavailable optional check. Unselected concerns
// are not skipped checks; for example documents mode does not select graph rules.
type SkippedCheck struct {
	Check  string `json:"check"`
	Reason string `json:"reason"`
}

// Report is the versioned machine-readable result. Complete means every
// applicable required check ran; optional profile-dependent checks may be
// explicitly skipped when no profile exists. Invalid inputs can prevent later checks.
type Report struct {
	SchemaVersion         int              `json:"schema_version"`
	Mode                  Mode             `json:"mode"`
	Status                string           `json:"status"`
	Complete              bool             `json:"complete"`
	Scope                 string           `json:"scope"`
	EnableHidden          bool             `json:"enable_hidden"`
	ProfilePath           string           `json:"profile_path"`
	ProfileLoaded         bool             `json:"profile_loaded"`
	ProfileRequired       bool             `json:"profile_required"`
	TypeVocabularyChecked bool             `json:"type_vocabulary_checked"`
	InputSHA256           string           `json:"input_sha256,omitempty"`
	Files                 []string         `json:"files"`
	ExcludedDirectories   []string         `json:"excluded_directories,omitempty"`
	IgnoreFile            string           `json:"ignore_file,omitempty"`
	IgnoredFiles          []string         `json:"ignored_files,omitempty"`
	IgnoredDirectories    []string         `json:"ignored_directories,omitempty"`
	ChecksCompleted       []string         `json:"checks_completed"`
	ChecksNotCompleted    []string         `json:"checks_not_completed,omitempty"`
	ChecksSkipped         []SkippedCheck   `json:"checks_skipped"`
	Findings              []Finding        `json:"findings"`
	InvariantMatches      []InvariantMatch `json:"invariant_matches"`
	Summary               Summary          `json:"summary"`
}

// ExitCode returns 0 only for a complete pass, 1 for known violations and 2
// when the selected validation could not be completed.
func (r Report) ExitCode() int {
	if r.Status == "violations" {
		return 1
	}
	if r.Status == "passed" && r.Complete {
		return 0
	}
	return 2
}

// Incomplete constructs a result for command-level cancellation or failure.
func Incomplete(opts Options, err error) Report {
	r := newReport(opts)
	r.fail(err)
	r.markIncompleteChecks()
	return r
}

func newReport(opts Options) Report {
	scope := opts.Path
	if opts.FilePath != "" {
		scope = opts.FilePath
	}
	return Report{
		SchemaVersion: 1, Mode: opts.Mode, Status: "incomplete",
		Scope: scope, EnableHidden: opts.EnableHidden, ProfilePath: opts.Profile,
		ProfileRequired: opts.RequireProfile || opts.Mode == Profile || opts.Profile != "",
		Files:           []string{}, ChecksCompleted: []string{}, Findings: []Finding{},
		ChecksSkipped: []SkippedCheck{}, InvariantMatches: []InvariantMatch{},
	}
}

func (r *Report) add(f Finding) {
	r.Findings = append(r.Findings, f)
	switch f.Severity {
	case "error":
		r.Summary.Errors++
	case "warning":
		r.Summary.Warnings++
	default:
		r.Summary.Notifications++
	}
	if f.Blocking {
		r.Summary.Blocking++
	}
}

func (r *Report) fail(err error) {
	r.Status = "incomplete"
	r.Complete = false
	r.add(Finding{Code: "INCOMPLETE", Severity: "error", Message: err.Error(), Blocking: true})
}

// markIncompleteChecks discloses selected checks without a completed result.
func (r *Report) markIncompleteChecks() {
	if r.Complete {
		return
	}
	checks := []string{"profile"}
	if r.Mode != Profile {
		checks = append(checks, "ignore_policy")
	}
	switch r.Mode {
	case All, Documents:
		checks = append(checks, "documents", "type_vocabulary")
	case Graph:
		checks = append(checks, "indexability", "type_vocabulary")
	case Profile:
	default:
		return
	}
	if r.Mode == All || r.Mode == Graph {
		checks = append(checks, "inventory", "external_targets", "dangling", "profile_violations",
			"invariants", "orphans", "superseded_deps", "untyped_references")
	}
	checks = append(checks, "unchanged_inputs")
	for _, check := range checks {
		if slices.Contains(r.ChecksCompleted, check) || slices.ContainsFunc(r.ChecksSkipped, func(s SkippedCheck) bool {
			return s.Check == check
		}) {
			continue
		}
		r.ChecksNotCompleted = append(r.ChecksNotCompleted, check)
	}
}

type input struct {
	data []byte
	info fs.FileInfo
}

// Run evaluates immutable captured bytes and then checks the original inputs
// again. No success is returned on a changed inventory, changed file, read
// error, missing indexed file, or unrecognized graph finding.
func Run(ctx context.Context, opts Options) (r Report) {
	r = newReport(opts)
	defer r.markIncompleteChecks()
	if opts.Mode != All && opts.Mode != Documents && opts.Mode != Profile && opts.Mode != Graph {
		r.fail(fmt.Errorf("unknown validation mode %q", opts.Mode))
		return r
	}
	if opts.FilePath != "" && (opts.Mode != Documents || filepath.Clean(opts.Path) != ".") {
		r.fail(fmt.Errorf("file_path requires documents mode and cannot be combined with a subtree path"))
		return r
	}
	if len(opts.KnownTypes) > 0 && opts.Mode != Documents {
		r.fail(fmt.Errorf("known_types requires documents mode"))
		return r
	}
	root, err := filepath.Abs(opts.Root)
	if err != nil {
		r.fail(err)
		return r
	}
	if err := ctx.Err(); err != nil {
		r.fail(err)
		return r
	}
	profilePath := opts.Profile
	if profilePath == "" {
		profilePath = filepath.Join(root, ".okf-profile.yaml")
	} else if !filepath.IsAbs(profilePath) {
		profilePath = filepath.Join(root, profilePath)
	}
	r.ProfilePath = displayPath(root, profilePath)
	profileInput, err := readInput(profilePath)
	if cancelErr := ctx.Err(); cancelErr != nil {
		r.fail(cancelErr)
		return r
	}
	profileMissing := os.IsNotExist(err) && !r.ProfileRequired
	if err != nil && !profileMissing {
		r.fail(fmt.Errorf("read profile %s: %w", r.ProfilePath, err))
		return r
	}
	var prof *profile.Profile
	knownTypes := opts.KnownTypes
	if !profileMissing {
		prof, err = profile.ParseStrict(profileInput.data)
		if cancelErr := ctx.Err(); cancelErr != nil {
			r.fail(cancelErr)
			return r
		}
		if err != nil {
			r.add(Finding{Code: "PROFILE_INVALID", Severity: "error", File: r.ProfilePath, Message: err.Error(), Blocking: true})
			r.Status = "violations"
			return r
		}
		r.ProfileLoaded = true
		r.ChecksCompleted = append(r.ChecksCompleted, "profile")
		knownTypes = make([]string, 0, len(prof.ConceptTypes))
		for _, typ := range prof.ConceptTypes {
			knownTypes = append(knownTypes, typ.Name)
		}
	} else {
		r.ChecksSkipped = append(r.ChecksSkipped, SkippedCheck{Check: "profile", Reason: "profile_missing"})
		if opts.Mode == All || opts.Mode == Graph {
			for _, check := range []string{"profile_violations", "invariants", "superseded_deps", "untyped_references"} {
				r.ChecksSkipped = append(r.ChecksSkipped, SkippedCheck{Check: check, Reason: "profile_missing"})
			}
		}
	}
	if opts.Mode == Profile {
		if err := unchangedProfile(profilePath, profileInput, false); err != nil {
			r.fail(err)
			return r
		}
		if err := ctx.Err(); err != nil {
			r.fail(err)
			return r
		}
		r.InputSHA256 = fmt.Sprintf("%x", sha256.Sum256(profileInput.data))
		r.ChecksCompleted = append(r.ChecksCompleted, "unchanged_inputs")
		r.Status, r.Complete = "passed", true
		return r
	}

	scope := opts.Path
	singleFile := opts.FilePath != ""
	if singleFile {
		scope = opts.FilePath
	}
	if scope == "" {
		scope = "."
	}
	if !filepath.IsAbs(scope) {
		scope = filepath.Join(root, scope)
	}
	scope = filepath.Clean(scope)
	if err := checkScope(root, scope, singleFile); err != nil {
		r.fail(err)
		return r
	}
	r.Scope = displayPath(root, scope)
	ignore, err := scanner.LoadIgnore(root)
	if err != nil {
		r.fail(err)
		return r
	}
	r.IgnoreFile = ignore.File()
	r.ChecksCompleted = append(r.ChecksCompleted, "ignore_policy")
	scanOpts := scanner.ScanOptions{EnableHidden: opts.EnableHidden, RequireRegular: true, ExcludeDirs: opts.ExcludeDirs, Ignore: ignore}
	files, docPaths, excluded, err := inventory(root, scope, scanOpts)
	if err != nil {
		r.fail(err)
		return r
	}
	if err := ctx.Err(); err != nil {
		r.fail(err)
		return r
	}
	r.Files = files
	r.ExcludedDirectories = excluded.directories
	r.IgnoredFiles, r.IgnoredDirectories = excluded.ignoredFiles, excluded.ignoredDirs
	r.Summary.Files = len(files)
	r.Summary.Documents = len(docPaths)
	r.Summary.Reserved = len(files) - len(docPaths)
	inputs := make(map[string]input, len(files))
	contents := make(map[string][]byte, len(files))
	for _, path := range files {
		if err := ctx.Err(); err != nil {
			r.fail(err)
			return r
		}
		captured, err := readInput(filepath.Join(root, path))
		if err != nil {
			r.fail(fmt.Errorf("read %s: %w", path, err))
			return r
		}
		inputs[path], contents[path] = captured, captured.data
	}
	resources := resourceSnapshot{root: root, entries: make(map[string]fs.FileInfo)}
	r.InputSHA256 = digest(profileInput.data, files, contents, resources.entries, ignore.Digest())
	r.TypeVocabularyChecked = len(knownTypes) > 0
	if !r.TypeVocabularyChecked {
		r.ChecksSkipped = append(r.ChecksSkipped, SkippedCheck{Check: "type_vocabulary", Reason: "profile_missing"})
	}
	if len(files) == 0 {
		r.add(Finding{Code: "EMPTY_CORPUS", Severity: "error", File: r.Scope, Message: "validation scope contains no Markdown files", Blocking: true})
	} else if prof != nil && opts.Mode != Documents && len(docPaths) == 0 {
		r.add(Finding{Code: "EMPTY_CORPUS", Severity: "error", File: r.Scope, Message: "profile-backed graph validation requires at least one concept document", Blocking: true})
	}
	docErrors := false
	for _, path := range files {
		if err := ctx.Err(); err != nil {
			r.fail(err)
			return r
		}
		var findings []validator.Finding
		if docPaths[path] {
			findings, err = validator.ValidateDocContent(path, contents[path], knownTypes)
			if err == nil && prof != nil && len(opts.KnownTypes) > 0 {
				// A caller vocabulary can narrow the canonical profile vocabulary,
				// but cannot make a profile-unknown type valid.
				extra, extraErr := validator.ValidateDocContent(path, contents[path], opts.KnownTypes)
				err = extraErr
				hasUnknownType := false
				for _, finding := range findings {
					hasUnknownType = hasUnknownType || finding.Code == "W3"
				}
				for _, finding := range extra {
					if finding.Code == "W3" && !hasUnknownType {
						finding.Message = "caller known_types restriction: " + finding.Message
						findings = append(findings, finding)
					}
				}
			}
		} else if opts.Mode != Graph {
			findings, err = validator.ValidateReservedContent(path, path, contents[path])
		}
		if cancelErr := ctx.Err(); cancelErr != nil {
			r.fail(cancelErr)
			return r
		}
		if err != nil {
			r.fail(err)
			return r
		}
		for _, f := range findings {
			if opts.Mode == Graph && f.Severity != validator.SeverityError && f.Code != "W3" {
				continue // Graph requires indexability/types, not presentation metadata.
			}
			severity := "notification"
			if f.Severity == validator.SeverityError {
				severity, docErrors = "error", true
			} else if f.Severity == validator.SeverityWarning {
				severity = "warning"
			}
			r.add(Finding{Code: f.Code, Severity: severity, File: path, Line: f.Line, Message: f.Message, Blocking: f.Severity != validator.SeverityNotification})
		}
	}
	if opts.Mode == Graph {
		r.ChecksCompleted = append(r.ChecksCompleted, "indexability")
	} else {
		r.ChecksCompleted = append(r.ChecksCompleted, "documents")
	}
	if r.TypeVocabularyChecked {
		r.ChecksCompleted = append(r.ChecksCompleted, "type_vocabulary")
	}
	if opts.Mode != Documents && !docErrors {
		idx := index.New(root, scanOpts, prof)
		if err := idx.RebuildFromSnapshotContext(ctx, contents, resources.lookup); err != nil {
			r.fail(fmt.Errorf("build captured index: %w", err))
			return r
		}
		if err := checkInventory(files, docPaths, idx); err != nil {
			r.fail(err)
			return r
		}
		r.ChecksCompleted = append(r.ChecksCompleted, "inventory")
		g := idx.Graph()
		for _, ref := range g.ExternalRefs {
			if err := ctx.Err(); err != nil {
				r.fail(err)
				return r
			}
			target := filepath.FromSlash(ref.Path)
			info, err := resources.inspect(target)
			if err != nil {
				r.fail(fmt.Errorf("inspect external_refs target %q from %s: %w", ref.Path, ref.Document, err))
				return r
			}
			if info == nil || !info.Mode().IsRegular() {
				r.add(Finding{Code: "missing_external_target", Severity: "error", File: ref.Document, Target: ref.Path,
					LinkOrigin: graph.LinkOrigin{FileLine: ref.FileLine},
					Message:    "external_refs requires an existing regular file in the repository", Blocking: true})
			}
		}
		r.InputSHA256 = digest(profileInput.data, files, contents, resources.entries, ignore.Digest())
		r.ChecksCompleted = append(r.ChecksCompleted, "external_targets")
		if prof != nil {
			for _, inv := range prof.Invariants {
				if err := ctx.Err(); err != nil {
					r.fail(err)
					return r
				}
				matched := 0
				for _, node := range g.Nodes {
					if inv.SourceType == "*" || inv.SourceType == node.Type {
						matched++
					}
				}
				r.InvariantMatches = append(r.InvariantMatches, InvariantMatch{ID: inv.ID, SourceType: inv.SourceType, Matched: matched})
			}
		}
		if err := ctx.Err(); err != nil {
			r.fail(err)
			return r
		}
		integrity := g.Integrity()
		if err := ctx.Err(); err != nil {
			r.fail(err)
			return r
		}
		for _, f := range integrity.Findings {
			switch f.Check {
			case "dangling", "profile_violations", "cardinality_violation":
				r.add(Finding{Code: f.Check, Severity: f.Severity, File: f.Source, BodyLine: f.BodyLine, LinkOrigin: f.LinkOrigin, Target: f.Target, Heading: f.Heading, Message: f.Message, Blocking: true})
			case "orphans", "superseded_deps", "untyped_references":
				// Preserve these analyses as advisories: the profile does not
				// prohibit isolated concepts, historical links or ordinary navigation.
				r.add(Finding{Code: f.Check, Severity: f.Severity, File: f.Source, BodyLine: f.BodyLine, LinkOrigin: f.LinkOrigin, Target: f.Target, Heading: f.Heading, Message: f.Message})
			default:
				r.fail(fmt.Errorf("unsupported graph finding %q", f.Check))
				return r
			}
		}
		if prof != nil {
			r.ChecksCompleted = append(r.ChecksCompleted, "dangling", "profile_violations", "invariants", "orphans", "superseded_deps", "untyped_references")
		} else {
			r.ChecksCompleted = append(r.ChecksCompleted, "dangling", "orphans")
		}
	}
	if err := unchanged(ctx, root, scope, scanOpts, files, excluded, inputs, profilePath, profileInput, profileMissing, singleFile); err != nil {
		r.fail(err)
		return r
	}
	if err := resources.unchanged(ctx); err != nil {
		r.fail(err)
		return r
	}
	r.ChecksCompleted = append(r.ChecksCompleted, "unchanged_inputs")
	r.Complete = opts.Mode == Documents || !docErrors
	r.Status = "passed"
	if r.Summary.Blocking > 0 {
		r.Status = "violations"
	}
	return r
}

func checkScope(root, scope string, singleFile bool) error {
	rel, err := filepath.Rel(root, scope)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("validation path must be inside the working directory")
	}
	// Rel can compare root components case-insensitively on Windows. Do
	// not validate a reconstruction and then scan a differently spelled path.
	if scope != filepath.Join(root, rel) {
		return fmt.Errorf("validation path must use the exact working-directory spelling: %q", scope)
	}
	current := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == ".git" || part == ".hg" || part == ".svn" {
			return fmt.Errorf("validation path must not select VCS internals: %s", scope)
		}
		// Lstat can resolve a case variant or another filesystem alias even
		// though WalkDir and the case-sensitive ignore matcher use actual
		// entry names. Require exact names before admitting each component.
		if part != "." {
			entries, err := os.ReadDir(current)
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(entries, func(entry fs.DirEntry) bool {
				return entry.Name() == part
			}) {
				return fmt.Errorf("validation path component %q has no exact directory entry in %q; use the on-disk spelling", part, current)
			}
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if singleFile && current == scope {
			if filepath.Ext(current) != ".md" || !info.Mode().IsRegular() {
				return fmt.Errorf("file_path must select a regular Markdown file: %s", current)
			}
			return nil
		}
		if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
			return fmt.Errorf("validation path must contain only real directories: %s", current)
		}
	}
	return nil
}

// scopeExclusions records the observed pruned entries, not their contents.
type scopeExclusions struct {
	directories  []string
	ignoredFiles []string
	ignoredDirs  []string
}

func inventory(root, scope string, opts scanner.ScanOptions) ([]string, map[string]bool, scopeExclusions, error) {
	var excluded scopeExclusions
	relScope, err := filepath.Rel(root, scope)
	if err != nil {
		return nil, nil, excluded, err
	}
	for _, part := range strings.Split(relScope, string(filepath.Separator)) {
		if opts.ExcludesDir(part) {
			return nil, nil, excluded, fmt.Errorf("validation path selects an excluded directory: %s", scope)
		}
	}
	if opts.Ignore == nil {
		opts.Ignore, err = scanner.LoadIgnore(root)
		if err != nil {
			return nil, nil, excluded, err
		}
	}
	// Reject direct selections inside an ignored subtree, even when hidden
	// directory rules would otherwise prune the selected root.
	info, err := os.Lstat(scope)
	if err != nil {
		return nil, nil, excluded, err
	}
	ignored, err := opts.Ignore.Matches(scope, info.IsDir())
	if err != nil {
		return nil, nil, excluded, err
	}
	if ignored {
		return nil, nil, excluded, fmt.Errorf("selected scope is ignored by %s: %s", scanner.IgnoreFilename, scope)
	}
	result, err := scanner.ScanAll(scope, opts)
	if err != nil {
		return nil, nil, excluded, err
	}
	paths := make([]string, 0, len(result.Docs)+len(result.Reserved))
	docs := make(map[string]bool, len(result.Docs))
	for _, group := range [][]string{result.Docs, result.Reserved} {
		for _, path := range group {
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return nil, nil, excluded, err
			}
			paths = append(paths, rel)
		}
	}
	for _, path := range result.Docs {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil, nil, excluded, err
		}
		docs[rel] = true
	}
	excluded.directories = sortedDisplayPaths(root, result.ExcludedDirs)
	excluded.ignoredFiles = sortedDisplayPaths(root, result.IgnoredFiles)
	excluded.ignoredDirs = sortedDisplayPaths(root, result.IgnoredDirs)
	sort.Strings(paths)
	return paths, docs, excluded, nil
}

func sortedDisplayPaths(root string, paths []string) []string {
	var result []string
	for _, path := range paths {
		result = append(result, displayPath(root, path))
	}
	sort.Strings(result)
	return result
}

func readInput(path string) (input, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return input{}, err
	}
	if !before.Mode().IsRegular() {
		return input{}, fmt.Errorf("input must be a regular file, not a symlink or device: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return input{}, err
	}
	after, err := os.Lstat(path)
	if err != nil {
		return input{}, err
	}
	if !sameInfo(before, after) || int64(len(data)) != after.Size() {
		return input{}, fmt.Errorf("input changed while being read: %s", path)
	}
	return input{data: data, info: after}, nil
}

func sameInfo(a, b fs.FileInfo) bool {
	return os.SameFile(a, b) && a.Mode() == b.Mode() && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func unchangedProfile(path string, original input, missing bool) error {
	current, err := readInput(path)
	if missing && os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if missing || !sameInfo(original.info, current.info) || !bytes.Equal(original.data, current.data) {
		return fmt.Errorf("profile changed during validation: %s", path)
	}
	return nil
}

func unchanged(ctx context.Context, root, scope string, opts scanner.ScanOptions, files []string, excluded scopeExclusions, original map[string]input, profilePath string, profileInput input, profileMissing, singleFile bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := unchangedProfile(profilePath, profileInput, profileMissing); err != nil {
		return err
	}
	if err := checkScope(root, scope, singleFile); err != nil {
		return err
	}
	current, _, currentExcluded, err := inventory(root, scope, opts)
	if err != nil {
		return err
	}
	if !slices.Equal(excluded.directories, currentExcluded.directories) {
		return fmt.Errorf("excluded directory inventory changed during validation")
	}
	if !slices.Equal(excluded.ignoredFiles, currentExcluded.ignoredFiles) ||
		!slices.Equal(excluded.ignoredDirs, currentExcluded.ignoredDirs) {
		return fmt.Errorf("ignored path inventory changed during validation")
	}
	if len(current) != len(files) {
		return fmt.Errorf("file inventory changed during validation")
	}
	for i, path := range current {
		if err := ctx.Err(); err != nil {
			return err
		}
		if path != files[i] {
			return fmt.Errorf("file inventory changed during validation")
		}
		value, err := readInput(filepath.Join(root, path))
		if err != nil {
			return err
		}
		if !sameInfo(original[path].info, value.info) || !bytes.Equal(original[path].data, value.data) {
			return fmt.Errorf("input changed during validation: %s", path)
		}
	}
	if err := opts.Ignore.Unchanged(); err != nil {
		return err
	}
	return ctx.Err()
}

func checkInventory(files []string, docs map[string]bool, idx *index.Index) error {
	indexed := make(map[string]bool, len(files))
	for _, doc := range idx.Docs() {
		if !docs[doc.FilePath] || indexed[doc.FilePath] {
			return fmt.Errorf("index contains an unexpected or repeated concept: %s", doc.FilePath)
		}
		indexed[doc.FilePath] = true
	}
	for _, reserved := range idx.Reserved() {
		if docs[reserved.FilePath] || indexed[reserved.FilePath] {
			return fmt.Errorf("index contains an unexpected or repeated reserved file: %s", reserved.FilePath)
		}
		indexed[reserved.FilePath] = true
	}
	if len(indexed) != len(files) || len(idx.Graph().Nodes) != len(docs) {
		return fmt.Errorf("index/graph inventory mismatch: found %d files and %d concepts, expected %d files and %d concepts", len(indexed), len(idx.Graph().Nodes), len(files), len(docs))
	}
	for _, path := range files {
		if !indexed[path] {
			return fmt.Errorf("file was omitted from the index: %s", path)
		}
	}
	return nil
}

func displayPath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}

func digest(profileData []byte, files []string, contents map[string][]byte, resources map[string]fs.FileInfo, ignoreHash string) string {
	h := sha256.New()
	// Hash writes cannot fail.
	_, _ = fmt.Fprintf(h, "profile\x00%x\x00", sha256.Sum256(profileData))
	if ignoreHash != "" {
		_, _ = fmt.Fprintf(h, "ignore\x00%s\x00", ignoreHash)
	}
	for _, path := range files {
		_, _ = fmt.Fprintf(h, "%s\x00%x\x00", filepath.ToSlash(path), sha256.Sum256(contents[path]))
	}
	for _, path := range resourcePaths(resources) {
		// Navigation and external file checks use only existence and kind.
		// Resource content is not read or represented as a concept. Keep the
		// fingerprint portable across checkouts by excluding inode/time data.
		kind := "missing"
		if info := resources[path]; info != nil {
			kind = "file"
			if info.IsDir() {
				kind = "directory"
			}
		}
		_, _ = fmt.Fprintf(h, "resource\x00%s\x00%s\x00", filepath.ToSlash(path), kind)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}
