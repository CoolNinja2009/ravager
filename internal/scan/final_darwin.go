//go:build darwin

package scan

import (
	"os"
	"path/filepath"
)

// FinalPath gives the path with the links resolved (filepath.EvalSymlinks), as the Linux code does without
// /proc. It first reads the path without following a link, so a path that does not exist gives an error. The
// clean compares the key of the result with the key of the path: a link as the last part or in a folder above
// gives another key, so the clean keeps the item. golang.org/x/sys/unix has no fcntl call with a buffer for
// F_GETPATH, and Ravager does not use unsafe for it.
func FinalPath(path string) (string, error) {
	if _, err := os.Lstat(path); err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}
