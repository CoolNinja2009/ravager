//go:build darwin || linux

package scan

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// ReadDirExact lists a folder with the exact reader (phase 2) of macOS and Linux. It opens the folder only,
// without a link in the path where the system can refuse it (openFolder), reads the names, and reads each
// name through the descriptor of the folder (statx on Linux, fstatat on macOS) without following a link. No
// file is opened. Each entry has the allocated size, the inode number (ID), the number of links, the write
// time, the creation time, and the access time when the access time of the volume is a sign of use. A folder
// that is a link, or an online-only folder of macOS, gives ErrFolderReparse. There is no fall back to the fast
// reader: the reader of each name works on each kernel.
func ReadDirExact(path string) ([]Entry, error) {
	fd, err := openFolder(path)
	if err != nil {
		if errors.Is(err, unix.ELOOP) {
			return nil, ErrFolderReparse
		}
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	defer unix.Close(fd)
	dir, err := fstatInfo(fd)
	switch {
	case err != nil:
		return nil, &os.PathError{Op: "fstat", Path: path, Err: err}
	case dir.Mode&modeType != modeDir:
		return nil, &os.PathError{Op: "open", Path: path, Err: unix.ENOTDIR}
	case dir.Flags&sfDataless != 0:
		return nil, ErrFolderReparse
	}
	return listAt(fd, path, dir, true, volumeAtime(fd, dir, path))
}

// FileLinks gives the number of links and the inode number of one file. It reads the entry with lstat and
// opens no file. The measure calls it only when the reader did not give the number of links.
func FileLinks(path string) (links uint32, id uint64, err error) {
	s, err := statPath(path, false)
	if err != nil {
		return 0, 0, &os.PathError{Op: "lstat", Path: path, Err: err}
	}
	return uint32(min(s.Nlink, uint64(^uint32(0)))), s.Ino, nil
}

// quietLinkError is true for an error of one file that is expected: access to it is denied, or it was
// removed during the scan.
func quietLinkError(err error) bool {
	return errors.Is(err, unix.ENOENT) || errors.Is(err, unix.ENOTDIR) || errors.Is(err, unix.EACCES) ||
		errors.Is(err, unix.EPERM)
}
