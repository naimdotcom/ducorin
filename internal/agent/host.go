package agent

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// AllowedFolder resolves symlinks first, so a link inside an allowed root can't point outside it.
func AllowedFolder(folder string, allowedRoots []string) (string, error) {
	real, err := filepath.EvalSymlinks(folder)
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrFolderMissing
	}
	if err != nil {
		return "", err
	}
	for _, root := range allowedRoots {
		realRoot, err := filepath.EvalSymlinks(root)
		if err != nil {
			continue
		}
		if real == realRoot || strings.HasPrefix(real, realRoot+string(filepath.Separator)) {
			return real, nil
		}
	}
	return "", ErrOutsideRoots
}
