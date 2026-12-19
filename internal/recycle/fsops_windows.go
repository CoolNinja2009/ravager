//go:build windows

package recycle

import (
	"errors"
	"time"

	"golang.org/x/sys/windows"

	"ravager/internal/env"
)

// renameNoReplace renames an entry on the same volume. It never replaces an entry that exists and never
// copies: MoveFileExW without MOVEFILE_REPLACE_EXISTING and without MOVEFILE_COPY_ALLOWED. A rename of a link
// renames the link, not its target.
func renameNoReplace(src, dst string) error {
	s16, err := windows.UTF16PtrFromString(env.Long(src))
	if err != nil {
		return err
	}
	d16, err := windows.UTF16PtrFromString(env.Long(dst))
	if err != nil {
		return err
	}
	return windows.MoveFileEx(s16, d16, 0)
}

// noFlag is false on Windows: MoveFileExW without MOVEFILE_REPLACE_EXISTING never replaces an entry on each
// file system.
func noFlag(err error) bool { return false }

// whyOfRename gives the why code of a failed rename. A folder with a file that a process keeps open cannot
// be renamed (ERROR_ACCESS_DENIED), and a file that is open without FILE_SHARE_DELETE neither
// (ERROR_SHARING_VIOLATION).
func whyOfRename(err error) string {
	switch {
	case errors.Is(err, windows.ERROR_SHARING_VIOLATION), errors.Is(err, windows.ERROR_LOCK_VIOLATION),
		errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return WhyInUse
	}
	return WhyMoveFailed
}

// setDirTime sets the modification time of a folder. It opens the folder itself and not the target of a
// link (FILE_FLAG_OPEN_REPARSE_POINT), and it refuses a link or a file.
func setDirTime(path string, t time.Time) error {
	p16, err := windows.UTF16PtrFromString(env.Long(path))
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(p16, windows.FILE_WRITE_ATTRIBUTES|windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return errors.New("not a folder")
	}
	ft := windows.NsecToFiletime(t.UnixNano())
	return windows.SetFileTime(h, nil, nil, &ft)
}
