//go:build linux

package scan

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/sys/unix"
)

// FinalPath opens a path without following a link as the last part (O_PATH | O_NOFOLLOW: no file is opened
// for a read) and reads the link /proc/self/fd/<n>, which the kernel gives as the real path of the
// descriptor. The clean compares the key of the result with the key of the path: a difference means a link in
// a folder above, or a changed path. When /proc is not there, it compares with filepath.EvalSymlinks.
func FinalPath(path string) (string, error) {
	fd, err := unix.Open(path, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", &os.PathError{Op: "open", Path: path, Err: err}
	}
	defer unix.Close(fd)
	p, err := os.Readlink("/proc/self/fd/" + strconv.Itoa(fd))
	if err == nil {
		return p, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}
