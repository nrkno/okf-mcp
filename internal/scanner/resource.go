package scanner

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// ErrOutsideRoot reports a path that cannot be shown to resolve inside the scan
// root. It never carries the resolved target, so it is safe to return to clients.
var ErrOutsideRoot = errors.New("path does not resolve inside the scan root")

// ReadFile reads the file at rel, a clean path relative to root. Symbolic links
// are followed only when their real location is inside root; otherwise the error
// wraps ErrOutsideRoot. Every read goes through os.Root, so replacing a file or
// parent directory with an outside link during the call cannot redirect it.
// Root itself may be reached through a symbolic link.
func ReadFile(root, rel string) ([]byte, error) {
	outside := fmt.Errorf("%w: %q", ErrOutsideRoot, filepath.ToSlash(rel))
	if !filepath.IsLocal(rel) {
		return nil, outside
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()

	if data, err := dir.ReadFile(rel); err == nil {
		return data, nil
	}

	// os.Root also refuses links that point back into root through an absolute
	// path or a parent of root. Resolve those, then read the resolved path
	// through os.Root, which still enforces containment.
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	target, err := filepath.EvalSymlinks(filepath.Join(root, rel))
	if err != nil {
		if _, statErr := dir.Lstat(rel); os.IsNotExist(statErr) {
			return nil, statErr // rel itself is missing, not a broken link.
		}
		return nil, outside // The original error can name the outside target.
	}
	realRel, err := filepath.Rel(realRoot, target)
	if err != nil || !filepath.IsLocal(realRel) {
		return nil, outside
	}
	data, err := dir.ReadFile(realRel)
	if err != nil {
		// The resolved path had no links. ELOOP, or an os.Root refusal (which has
		// no system error number), means that one appeared during the call. Other
		// system errors are ordinary read failures.
		var errno syscall.Errno
		if !errors.As(err, &errno) || errno == syscall.ELOOP {
			return nil, outside
		}
		return nil, err
	}
	return data, nil
}

// InspectResource resolves an ordinary local navigation target without reading
// its content. A nil FileInfo means the target does not exist. Only regular
// files and directories qualify; symbolic links and special files are errors.
// Each path component is checked, and os.Root confines lookups even if a parent
// directory is replaced while inspection runs. The caller decides whether an
// error is a blocking validation failure or a dangling navigation reference.
func InspectResource(root, target string) (result fs.FileInfo, retErr error) {
	if !filepath.IsLocal(target) || filepath.Clean(target) != target {
		return nil, fmt.Errorf("resource path must be clean and inside the scan root: %q", target)
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := dir.Close(); err != nil {
			result = nil
			retErr = errors.Join(retErr, err)
		}
	}()

	current := "."
	parts := strings.Split(target, string(filepath.Separator))
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err := dir.Lstat(current)
		if os.IsNotExist(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("unsupported symbolic link in resource path: %s", current)
		}
		if i < len(parts)-1 {
			if !info.IsDir() {
				return nil, nil
			}
			continue
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return nil, fmt.Errorf("unsupported non-regular resource: %s", current)
		}
		return info, nil
	}
	return nil, nil
}
