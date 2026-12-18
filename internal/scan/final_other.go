//go:build !windows

package scan

import (
	"os"
	"path/filepath"

	"ravager/internal/env"
)

// FinalPath gives the path with the links resolved.
func FinalPath(path string) (string, error) {
	if _, err := os.Lstat(path); err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(env.Short(path))
}
