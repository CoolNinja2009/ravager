//go:build windows

package fixture

import (
	"time"

	"golang.org/x/sys/windows"

	"ravager/internal/env"
)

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
