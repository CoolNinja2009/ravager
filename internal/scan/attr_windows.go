//go:build windows

package scan

import (
	"io/fs"
	"syscall"
)

// rawAttr reads the attributes of Windows from the find data. It does not use the mode bits of Go. When the
// data is not there, it returns the reparse bit, so the walker does not trust the entry.
func rawAttr(fi fs.FileInfo) uint32 {
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok && d != nil {
		return d.FileAttributes
	}
	return AttrReparse
}
