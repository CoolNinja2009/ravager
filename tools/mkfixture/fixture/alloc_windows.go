//go:build windows

package fixture

import (
	"unsafe"

	"golang.org/x/sys/windows"

	"ravager/internal/env"
)

// fileStandardInfo is FILE_STANDARD_INFO.
type fileStandardInfo struct {
	AllocationSize int64
	EndOfFile      int64
	NumberOfLinks  uint32
	DeletePending  bool
	Directory      bool
}

// allocOf opens one file for its attributes and gives its allocated size and its file ID. It does not use
// the folder listing, so it checks the exact reader of the scanner in an other way.
func allocOf(path string) (alloc int64, id uint64, err error) {
	p, err := windows.UTF16PtrFromString(env.Long(path))
	if err != nil {
		return 0, 0, err
	}
	h, err := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, 0, err
	}
	defer windows.CloseHandle(h)
	var si fileStandardInfo
	if err := windows.GetFileInformationByHandleEx(h, windows.FileStandardInfo, (*byte)(unsafe.Pointer(&si)),
		uint32(unsafe.Sizeof(si))); err != nil {
		return 0, 0, err
	}
	var bi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &bi); err != nil {
		return 0, 0, err
	}
	return si.AllocationSize, uint64(bi.FileIndexHigh)<<32 | uint64(bi.FileIndexLow), nil
}
