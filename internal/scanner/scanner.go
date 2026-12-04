// Package scanner walks a directory tree and returns the paths of all
// indexable OKF markdown files.
package scanner

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// reserved is the set of filenames that OKF reserves for its own use (I-4).
// These files are never returned by Scan even though they carry .md extension.
var reserved = map[string]bool{
	"index.md": true,
	"log.md":   true,
}

// vcsDirs is the set of VCS-internal directory names that are always skipped
// regardless of ScanOptions (I-19).
var vcsDirs = map[string]bool{
	".git": true,
	".hg":  true,
	".svn": true,
}

// ScanOptions controls optional scanner behaviour.
type ScanOptions struct {
	EnableHidden   bool     // traverse hidden directories (except VCS internals)
	RequireRegular bool     // reject non-regular Markdown inputs and symlinked directories
	ExcludeDirs    []string      // additional exact directory names, at any depth
	Ignore         *IgnorePolicy // captured root policy; nil discovers at scan root
}

// ValidateExcludeDir rejects ambiguous paths and Markdown filenames. Names are
// literal, case-sensitive basenames, not patterns or paths.
func ValidateExcludeDir(name string) error {
	if strings.TrimSpace(name) == "" || name == "." || name == ".." ||
		strings.ContainsAny(name, "/\\:\x00\r\n,") || filepath.Ext(name) == ".md" {
		return fmt.Errorf("invalid excluded directory name %q (use a non-Markdown basename)", name)
	}
	return nil
}

// ExcludesDir identifies dependency and explicitly excluded directory names.
func (opts ScanOptions) ExcludesDir(name string) bool {
	return name == "node_modules" || slices.Contains(opts.ExcludeDirs, name)
}

// ScanResult holds the results of a full directory scan.
type ScanResult struct {
	Docs         []string // absolute paths of indexable .md files
	Reserved     []string // absolute paths of reserved files (index.md, log.md)
	ExcludedDirs []string // absolute paths of pruned dependency/custom entries
	IgnoredFiles []string // absolute paths of ignored Markdown or symlink entries
	IgnoredDirs  []string // absolute paths of pruned .okfignore directories
}

// ScanAll walks dir recursively and returns both indexable and reserved file
// paths in a ScanResult.
//
// Skip rules (applied in order):
//  0. Dependency and configured directory names are pruned before symlink checks.
//  1. VCS-internal directories (.git, .hg, .svn) are always skipped (I-19).
//     Other hidden directories are skipped unless opts.EnableHidden is true (I-5).
//     .okfignore rules prune entries before strict symlink and Markdown checks.
//  2. Reserved filenames (index.md, log.md) are collected in Reserved, not Docs (I-4).
//  3. Files whose extension is not ".md" are skipped.
//  4. Directory entries themselves are never included in either slice.
//
// dir must be an absolute path; the caller is responsible for providing it.
// Returns an empty ScanResult, nil when dir exists but contains no matching files.
func ScanAll(dir string, opts ScanOptions) (ScanResult, error) {
	var result ScanResult
	for _, name := range opts.ExcludeDirs {
		if err := ValidateExcludeDir(name); err != nil {
			return result, err
		}
	}

	ignore := opts.Ignore
	if ignore == nil {
		var err error
		ignore, err = LoadIgnore(dir)
		if err != nil {
			return result, err
		}
	}

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		name := d.Name()

		// Prune directory names before reading their descendants or following
		// any target metadata. A matching symlink is outside the corpus too.
		if path != dir && opts.ExcludesDir(name) && (d.IsDir() || d.Type()&fs.ModeSymlink != 0) {
			result.ExcludedDirs = append(result.ExcludedDirs, path)
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}

		// Rule 1: VCS internals always skipped; other hidden dirs skipped unless EnableHidden is set (I-5, I-19).
		if d.IsDir() && strings.HasPrefix(name, ".") {
			if vcsDirs[name] {
				return fs.SkipDir
			}
			if !opts.EnableHidden {
				return fs.SkipDir
			}
		}

		isLink := d.Type()&fs.ModeSymlink != 0
		ignored, matchErr := ignore.Matches(path, d.IsDir() || (isLink && filepath.Ext(name) != ".md"))
		if matchErr != nil {
			return matchErr
		}
		if ignored {
			if path == dir {
				return fmt.Errorf("selected scope is ignored by %s: %s", IgnoreFilename, path)
			}
			if d.IsDir() {
				result.IgnoredDirs = append(result.IgnoredDirs, path)
				return fs.SkipDir
			}
			if filepath.Ext(name) == ".md" || isLink {
				result.IgnoredFiles = append(result.IgnoredFiles, path)
			}
			return nil
		}

		if opts.RequireRegular && d.Type()&fs.ModeSymlink != 0 {
			// Markdown links are unsupported inputs, whatever they point to.
			if reserved[name] || filepath.Ext(name) == ".md" {
				return fmt.Errorf("unsupported symbolic link in validation scope: %s", path)
			}
			// WalkDir never traverses symlinks. Inspect target metadata only to
			// distinguish unrelated file links from links that can hide a corpus.
			info, err := os.Stat(path)
			if os.IsNotExist(err) {
				return nil // No existing target subtree to omit.
			}
			if err != nil {
				return fmt.Errorf("cannot classify symbolic link in validation scope: %s: %w", path, err)
			}
			if info.IsDir() {
				return fmt.Errorf("unsupported symbolic link in validation scope: %s", path)
			}
			return nil // Unrelated non-Markdown file link; never read its content.
		}

		// Directories themselves are never added to results.
		if d.IsDir() {
			return nil
		}
		if opts.RequireRegular && (reserved[name] || filepath.Ext(name) == ".md") {
			info, infoErr := d.Info()
			if infoErr != nil {
				return infoErr
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("unsupported non-regular Markdown file: %s", path)
			}
		}

		// Rule 2: reserved filenames go into Reserved, not Docs (I-4).
		if reserved[name] {
			result.Reserved = append(result.Reserved, path)
			return nil
		}

		// Rule 3: only .md files qualify.
		if filepath.Ext(name) != ".md" {
			return nil
		}

		result.Docs = append(result.Docs, path)
		return nil
	})
	if err != nil {
		return ScanResult{}, err
	}

	if err := ignore.Unchanged(); err != nil {
		return ScanResult{}, err
	}
	return result, nil
}

// Scan walks dir recursively and returns the absolute paths of all indexable
// .md files found within. It delegates to ScanAll and returns only the Docs
// slice.
//
// dir must be an absolute path; the caller is responsible for providing it.
// Returns nil, nil when dir exists but contains no matching files.
func Scan(dir string) ([]string, error) {
	r, err := ScanAll(dir, ScanOptions{})
	if err != nil {
		return nil, err
	}
	return r.Docs, nil
}
