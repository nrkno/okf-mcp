package checker

import (
	"context"
	"fmt"
	"io/fs"
	"sort"

	"github.com/nrkno/plattform-okf-mcp/internal/scanner"
)

// resourceSnapshot captures metadata for local navigation and declared
// external files. A cached nil records absence.
// These files are not concept nodes and cannot satisfy profile invariants.
type resourceSnapshot struct {
	root    string
	entries map[string]fs.FileInfo
}

func (s *resourceSnapshot) lookup(target string) (bool, error) {
	info, err := s.inspect(target)
	return info != nil, err
}

func (s *resourceSnapshot) inspect(target string) (fs.FileInfo, error) {
	info, captured := s.entries[target]
	if !captured {
		var err error
		info, err = scanner.InspectResource(s.root, target)
		if err != nil {
			return nil, err
		}
		s.entries[target] = info
	}
	return info, nil
}

func (s *resourceSnapshot) unchanged(ctx context.Context) error {
	for _, path := range resourcePaths(s.entries) {
		if err := ctx.Err(); err != nil {
			return err
		}
		current, err := scanner.InspectResource(s.root, path)
		if err != nil {
			return fmt.Errorf("recheck resource %s: %w", path, err)
		}
		original := s.entries[path]
		if (original == nil) != (current == nil) || (original != nil && !sameInfo(original, current)) {
			return fmt.Errorf("resource changed during validation: %s", path)
		}
	}
	return ctx.Err()
}

func resourcePaths(entries map[string]fs.FileInfo) []string {
	paths := make([]string, 0, len(entries))
	for path := range entries {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}
