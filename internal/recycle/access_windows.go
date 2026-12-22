//go:build windows

package recycle

import (
	"errors"
	"path/filepath"

	"golang.org/x/sys/windows"

	"ravager/internal/env"
)

// NeedsAdmin tells if this process has no right to move the item: Windows denies DELETE on the item and
// FILE_DELETE_CHILD on its parent folder. A rename needs one of the two rights. An item that a process keeps
// open is not denied here, because the open asks for no data and shares all (a file open without
// FILE_SHARE_DELETE gives ERROR_SHARING_VIOLATION). An elevated process gets the rights of the administrators.
func NeedsAdmin(path string) bool {
	const fileDeleteChild = 0x0040 // winnt.h FILE_DELETE_CHILD
	return denied(path, windows.DELETE) && denied(filepath.Dir(path), fileDeleteChild)
}

func denied(path string, access uint32) bool {
	p16, err := windows.UTF16PtrFromString(env.Long(path))
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(p16, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}
	windows.CloseHandle(h)
	return false
}
