//go:build windows

package scan

import (
	"golang.org/x/sys/windows"

	"ravager/internal/env"
)

// FinalPath opens a path without following a link (FILE_FLAG_OPEN_REPARSE_POINT) and asks Windows for the
// final path of the handle (GetFinalPathNameByHandleW, FILE_NAME_NORMALIZED, VOLUME_NAME_DOS). The clean
// compares it with the normalised path: a difference means a link or a changed path.
func FinalPath(path string) (string, error) {
	p16, err := windows.UTF16PtrFromString(env.Long(path))
	if err != nil {
		return "", err
	}
	h, err := windows.CreateFile(p16, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), fileNameNormalized|volumeNameDOS)
	if err != nil {
		return "", err
	}
	return env.Short(windows.UTF16ToString(buf[:n])), nil
}

// WinBase.h (Windows SDK 10.0.26100.0): FILE_NAME_NORMALIZED and VOLUME_NAME_DOS.
const (
	fileNameNormalized = 0x0
	volumeNameDOS      = 0x0
)
