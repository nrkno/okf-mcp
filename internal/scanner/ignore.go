package scanner

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const IgnoreFilename = ".okfignore"
const maxIgnoreBytes = 1 << 20

// IgnorePolicy is an immutable capture of the root's optional ignore file.
// A missing file is recorded too, so its appearance invalidates a capture.
type IgnorePolicy struct {
	root  string
	data  []byte
	info  fs.FileInfo
	rules []ignoreRule
}

type ignoreRule struct {
	parts    []string
	basename bool
	dirOnly  bool
}

// LoadIgnore reads only the root policy. It never accepts a symlink or device.
func LoadIgnore(root string) (*IgnorePolicy, error) {
	policy := &IgnorePolicy{root: root}
	filename := filepath.Join(root, IgnoreFilename)
	before, err := os.Lstat(filename)
	if os.IsNotExist(err) {
		return policy, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", IgnoreFilename, err)
	}
	if !before.Mode().IsRegular() || before.Size() > maxIgnoreBytes {
		return nil, fmt.Errorf("%s must be a regular file of at most %d bytes", IgnoreFilename, maxIgnoreBytes)
	}
	f, err := os.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", IgnoreFilename, err)
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !sameIgnoreInfo(before, opened) {
		return nil, fmt.Errorf("%s changed while opening", IgnoreFilename)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxIgnoreBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", IgnoreFilename, err)
	}
	after, err := os.Lstat(filename)
	if err != nil || !sameIgnoreInfo(before, after) || int64(len(data)) != before.Size() || len(data) > maxIgnoreBytes {
		return nil, fmt.Errorf("%s changed while reading", IgnoreFilename)
	}
	rules, err := parseIgnore(data)
	if err != nil {
		return nil, err
	}
	policy.data, policy.info, policy.rules = data, after, rules
	return policy, nil
}

func sameIgnoreInfo(a, b fs.FileInfo) bool {
	return a != nil && b != nil && os.SameFile(a, b) && a.Mode() == b.Mode() &&
		a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// File reports the policy's root-relative name only when present.
func (p *IgnorePolicy) File() string {
	if p == nil || p.info == nil {
		return ""
	}
	return IgnoreFilename
}

// Digest identifies the original policy bytes, including an empty file.
func (p *IgnorePolicy) Digest() string {
	if p.File() == "" {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(p.data))
}

// Unchanged rechecks presence, identity, metadata and bytes.
func (p *IgnorePolicy) Unchanged() error {
	if p == nil {
		return nil
	}
	current, err := LoadIgnore(p.root)
	if err != nil {
		return err
	}
	if p.info == nil && current.info == nil {
		return nil
	}
	if !sameIgnoreInfo(p.info, current.info) || !bytes.Equal(p.data, current.data) {
		return fmt.Errorf("%s changed during capture", IgnoreFilename)
	}
	return nil
}

func parseIgnore(data []byte) ([]ignoreRule, error) {
	if !utf8.Valid(data) || bytes.ContainsRune(data, 0) {
		return nil, fmt.Errorf("%s must contain valid UTF-8 without NUL", IgnoreFilename)
	}
	var rules []ignoreRule
	for i, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		rule, err := parseIgnoreRule(line)
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", IgnoreFilename, i+1, err)
		}
		rules = append(rules, rule)
	}
	return rules, nil
}

func parseIgnoreRule(pattern string) (ignoreRule, error) {
	invalid := func() (ignoreRule, error) {
		return ignoreRule{}, fmt.Errorf("unsupported or malformed ignore pattern %q", pattern)
	}
	if strings.HasPrefix(pattern, "!") || strings.ContainsAny(pattern, "\\\r\n\t") {
		return invalid()
	}
	anchored := strings.HasPrefix(pattern, "/")
	dirOnly := strings.HasSuffix(pattern, "/")
	value := strings.TrimSuffix(strings.TrimPrefix(pattern, "/"), "/")
	parts := strings.Split(value, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || (part != "**" && strings.Contains(part, "**")) {
			return invalid()
		}
		if _, err := path.Match(part, ""); err != nil {
			return invalid()
		}
	}
	basename := !anchored && len(parts) == 1
	// A trailing /** matches descendants, not the directory itself.
	if len(parts) > 1 && parts[len(parts)-1] == "**" {
		parts[len(parts)-1] = "*"
		parts = append(parts, "**")
	}
	return ignoreRule{parts: parts, basename: basename, dirOnly: dirOnly}, nil
}

// Matches includes an ignored ancestor when a smaller scope is selected.
// isDir is true for directory entries and explicitly prunable directory-link
// candidates; no link target is followed to classify an ignored entry.
func (p *IgnorePolicy) Matches(filename string, isDir bool) (bool, error) {
	if p == nil {
		return false, nil
	}
	rel, err := filepath.Rel(p.root, filename)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false, fmt.Errorf("ignore match outside scan root: %q", filename)
	}
	if rel == "." || len(p.rules) == 0 {
		return false, nil
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i := range parts {
		for _, rule := range p.rules {
			if rule.dirOnly && i == len(parts)-1 && !isDir {
				continue
			}
			if rule.basename {
				matched, _ := path.Match(rule.parts[0], parts[i])
				if matched {
					return true, nil
				}
			} else if matchIgnoreParts(rule.parts, parts[:i+1]) {
				return true, nil
			}
		}
	}
	return false, nil
}

// Dynamic programming avoids exponential backtracking for multiple ** parts.
func matchIgnoreParts(pattern, names []string) bool {
	matched := make([]bool, len(names)+1)
	matched[0] = true
	for _, part := range pattern {
		next := make([]bool, len(matched))
		if part == "**" {
			next[0] = matched[0]
			for i := 1; i < len(next); i++ {
				next[i] = matched[i] || next[i-1]
			}
		} else {
			for i, name := range names {
				ok, _ := path.Match(part, name)
				next[i+1] = matched[i] && ok
			}
		}
		matched = next
	}
	return matched[len(names)]
}
