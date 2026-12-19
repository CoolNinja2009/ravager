//go:build darwin || linux

package trash

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"ravager/internal/env"
	"ravager/internal/recycle"
)

// The values of trash.go must be the values of the system. Each line fails to compile when a value differs.
var (
	_ [0]struct{} = [modeType - unix.S_IFMT]struct{}{}
	_ [0]struct{} = [modeDir - unix.S_IFDIR]struct{}{}
	_ [0]struct{} = [modeLink - unix.S_IFLNK]struct{}{}
	_ [0]struct{} = [modeSticky - unix.S_ISVTX]struct{}{}
)

// New makes the real Trash of the user of the environment e. Under "go test" it panics unless e is a fake
// environment whose home folder is in the temporary folder, so a test never touches the Trash of the user.
func New(e env.Env) *Trash {
	if testing.Testing() {
		f, ok := e.(*env.Fake)
		if !ok || !inTemp(f.Folder(env.Home)) {
			panic("trash: a test must use a fake environment with its home folder in the temporary folder")
		}
	}
	return newTrash(realFS{}, e, uint32(os.Getuid()))
}

// inTemp tells if a path is strictly inside the temporary folder of the system, as it is or with its links
// resolved (on macOS the temporary folder is below the link /var, and a fixture uses the resolved path).
func inTemp(p string) bool {
	st := env.StyleOf(env.Host)
	if st.Strictly(p, os.TempDir()) {
		return true
	}
	r, err := filepath.EvalSymlinks(os.TempDir())
	return err == nil && st.Strictly(p, r)
}

// realFS has the real file operations of the Trash.
type realFS struct{}

// Lstat reads an entry without a follow of a link.
func (realFS) Lstat(path string) (Stat, error) {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil {
		return Stat{}, &fs.PathError{Op: "lstat", Path: path, Err: err}
	}
	return statOf(&st), nil
}

// Mkdir makes one folder with the mode 0700. mkdir never follows a link as the last part: an entry that
// exists gives EEXIST.
func (realFS) Mkdir(path string) error { return os.Mkdir(path, 0o700) }

// Create makes a new file with exclusive creation. O_EXCL with O_CREAT fails on each entry that exists, also
// on a symbolic link.
func (realFS) Create(path string) (File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|unix.O_NOFOLLOW, 0o600)
}

// Rename is the rename of internal/recycle that never replaces an entry.
func (realFS) Rename(src, dst string) error { return recycle.RenameNoReplace(src, dst) }

// Remove removes a file with unlink. unlink never removes a folder, and it removes a link itself.
func (realFS) Remove(path string) error {
	if err := unix.Unlink(path); err != nil {
		return &fs.PathError{Op: "unlink", Path: path, Err: err}
	}
	return nil
}

// ReadFile reads a small file without a follow of a link.
func (realFS) ReadFile(path string) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 1<<20+1))
	if err != nil {
		return nil, err
	}
	if len(b) > 1<<20 {
		return nil, fmt.Errorf("%s is larger than 1 MiB", path)
	}
	return b, nil
}
