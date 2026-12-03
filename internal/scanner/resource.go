package scanner

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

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
