//go:build windows

// Package fixtime sets the times of the files of a fixture. It imports no code of Ravager except env, so a
// test of any package can use it (the package fixture imports the rule pack, so it cannot be a part of a test
// of a package that the pack uses).
package fixtime

import (
	"time"

	"golang.org/x/sys/windows"

	"ravager/internal/env"
)

// Settable is true when SetCreated sets the real creation time of a file. Windows can do this.
const Settable = true

// SetCreated sets the creation time of a file or a folder in a fixture. Tests use it to make an old download.
func SetCreated(path string, t time.Time) error {
	p, err := windows.UTF16PtrFromString(env.Long(path))
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(p, windows.FILE_WRITE_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	ft := windows.NsecToFiletime(t.UnixNano())
	return windows.SetFileTime(h, &ft, nil, nil)
}
