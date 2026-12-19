//go:build darwin || linux

package scan

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// The values of stat.go must be the values of the system. Each line fails to compile when a value differs.
var (
	_ [0]struct{} = [modeType - unix.S_IFMT]struct{}{}
	_ [0]struct{} = [modeDir - unix.S_IFDIR]struct{}{}
	_ [0]struct{} = [modeReg - unix.S_IFREG]struct{}{}
	_ [0]struct{} = [modeLink - unix.S_IFLNK]struct{}{}
)

// ReadDir lists a folder with the fast reader (phase 1) of macOS and Linux. It opens the folder without
// following a link as the last part (a link or an online-only folder gives ErrFolderReparse), reads the
// names, and reads each entry without following a link through the descriptor of the folder (statx on
// Linux, fstatat on macOS). No file is opened. Alloc is the same as Size, ID is 0 and Access is the zero time
// (only the exact reader decides the access time of a volume). The mount points come from isMountPoint. It
// returns the entries that it could read, also when it returns an error.
func ReadDir(path string) ([]Entry, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, openError(path, err)
	}
	defer unix.Close(fd)
	dir, err := fstatInfo(fd)
	switch {
	case err != nil:
		return nil, &os.PathError{Op: "fstat", Path: path, Err: err}
	case dir.Flags&sfDataless != 0:
		// An online-only folder of macOS: a listing downloads its content.
		return nil, ErrFolderReparse
	}
	return listAt(fd, path, dir, false, false)
}

// openError gives ErrFolderReparse when the open of a folder with O_NOFOLLOW failed because the path (or, with
// openat2 and O_NOFOLLOW_ANY, a part of it) is a link. Linux and macOS give ELOOP for O_NOFOLLOW on a link.
// A system can also give ENOTDIR for O_DIRECTORY on a link: then one lstat confirms that the path is a link.
func openError(path string, err error) error {
	switch {
	case errors.Is(err, unix.ELOOP):
		return ErrFolderReparse
	case errors.Is(err, unix.ENOTDIR):
		if s, serr := statPath(path, false); serr == nil && s.Mode&modeType == modeLink {
			return ErrFolderReparse
		}
	}
	return &os.PathError{Op: "open", Path: path, Err: err}
}

// listAt reads the names of the folder of fd and the stat data of each name through fd. A name that went away
// during the listing is left out. Another error gives an entry with Err.
func listAt(fd int, path string, dir statInfo, exact, atimeOK bool) ([]Entry, error) {
	names, err := readNames(fd, path)
	out := make([]Entry, 0, len(names))
	for _, n := range names {
		s, serr := lstatAt(fd, n, exact)
		switch {
		case errors.Is(serr, unix.ENOENT):
			continue
		case serr != nil:
			out = append(out, Entry{Name: n, Err: &os.PathError{Op: "lstat", Path: filepath.Join(path, n), Err: serr}})
			continue
		}
		markMountRoot(&s, dir, filepath.Join(path, n))
		e := entryOfStat(n, s, dir, exact, atimeOK)
		if exact {
			e.Access = newerTime(e.Access, extraAccess(path, n, s))
		}
		out = append(out, e)
	}
	return out, err
}

// readNames reads the names of the folder of fd (without "." and ".."). It does not close fd.
func readNames(fd int, path string) ([]string, error) {
	d, err := unix.Dup(fd)
	if err != nil {
		return nil, &os.PathError{Op: "dup", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(d), path)
	defer f.Close()
	return f.Readdirnames(-1)
}

// Stat reads one entry without following a link. Mount compares the entry with the folder above it (the
// folder above is read with the links followed, so a parent such as /var on macOS gives its real volume).
func Stat(path string) (Entry, error) {
	s, err := statPath(path, false)
	if err != nil {
		return Entry{}, &os.PathError{Op: "lstat", Path: path, Err: err}
	}
	dir := s
	if parent := filepath.Dir(path); parent != path {
		if ps, perr := statPath(parent, true); perr == nil {
			dir = ps
		}
	}
	markMountRoot(&s, dir, path)
	return entryOfStat(filepath.Base(path), s, dir, false, false), nil
}
