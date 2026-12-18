//go:build windows

package scan

import (
	"io/fs"
	"syscall"
	"time"
)

// rawAttr reads the attributes of Windows from the find data. It does not use the mode bits of Go. When the
// data is not there, it returns the reparse bit, so the walker does not trust the entry.
func rawAttr(fi fs.FileInfo) uint32 {
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok && d != nil {
		return d.FileAttributes
	}
	return AttrReparse
}

// accessTime reads the last access time from the find data. It gives the zero time when the data is not there.
func accessTime(fi interface{ Sys() any }) time.Time {
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok && d != nil {
		return time.Unix(0, d.LastAccessTime.Nanoseconds())
	}
	return time.Time{}
}

// createTime reads the creation time from the find data. It gives the zero time when the data is not there.
func createTime(fi interface{ Sys() any }) time.Time {
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok && d != nil {
		return time.Unix(0, d.CreationTime.Nanoseconds())
	}
	return time.Time{}
}
